package id.hpmirror;

import android.app.Notification;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Intent;
import android.hardware.display.DisplayManager;
import android.hardware.display.VirtualDisplay;
import android.media.AudioManager;
import android.media.AudioRecord;
import android.media.MediaCodec;
import android.media.MediaCodecInfo;
import android.media.MediaFormat;
import android.media.projection.MediaProjection;
import android.media.projection.MediaProjectionManager;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.util.DisplayMetrics;
import android.view.Display;
import android.view.Surface;

import java.io.BufferedOutputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.nio.ByteBuffer;

/** Merekam layar, meng-encode H.264, dan mengirimnya ke komputer. */
public class MirrorService extends Service {
    static volatile boolean running;
    static volatile String status = "Siap";

    private static final int PORT = 47800;
    private static final int MAX_SIDE = 1280;
    private static final int TYPE_CONFIG = 1, TYPE_KEY = 2, TYPE_DELTA = 3, TYPE_SCREEN = 4;
    static final int TYPE_AUDIO = 5;

    private volatile boolean stop;
    private volatile Socket socket;
    private Thread worker;
    private MediaProjection projection;
    private DataOutputStream out;
    private boolean wantAudio, wantMute;
    private int oldVolume = -1;

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        if (intent == null || worker != null) return START_NOT_STICKY;
        PendingIntent open = PendingIntent.getActivity(this, 0, new Intent(this, MainActivity.class), 0x04000000);
        startForeground(1, new Notification.Builder(this)
                .setSmallIcon(android.R.drawable.ic_menu_slideshow)
                .setContentTitle("HP Mirror")
                .setContentText("Layar sedang dikirim ke komputer")
                .setContentIntent(open)
                .build());
        running = true;
        status = "Menghubungkan...";
        final String host = intent.getStringExtra("host");
        final String code = intent.getStringExtra("code");
        wantAudio = intent.getBooleanExtra("audio", false);
        wantMute = intent.getBooleanExtra("mute", false);
        MediaProjectionManager m = (MediaProjectionManager) getSystemService(MEDIA_PROJECTION_SERVICE);
        try {
            projection = m.getMediaProjection(intent.getIntExtra("result", 0), (Intent) intent.getParcelableExtra("data"));
            projection.registerCallback(new MediaProjection.Callback() {
                @Override
                public void onStop() {
                    stopSelf();
                }
            }, new Handler());
        } catch (RuntimeException e) {
            status = "Gagal merekam layar: " + e.getMessage();
            stopSelf();
            return START_NOT_STICKY;
        }
        worker = new Thread() {
            @Override
            public void run() {
                try {
                    mirror(host, code);
                    status = "Berhenti";
                } catch (Exception e) {
                    status = stop ? "Berhenti" : "Terputus: " + e.getMessage();
                } finally {
                    stopSelf();
                }
            }
        };
        worker.start();
        return START_NOT_STICKY;
    }

    @Override
    public void onDestroy() {
        stop = true;
        close(socket);
        if (projection != null) projection.stop();
        running = false;
        super.onDestroy();
    }

    private static void close(Socket s) {
        try {
            if (s != null) s.close();
        } catch (IOException ignored) {
        }
    }

    /** Volume media HP dijadikan 0; volume di komputer diatur terpisah. */
    private void mutePhone() {
        try {
            AudioManager a = (AudioManager) getSystemService(AUDIO_SERVICE);
            int now = a.getStreamVolume(AudioManager.STREAM_MUSIC);
            a.setStreamVolume(AudioManager.STREAM_MUSIC, 0, 0);
            oldVolume = now;
        } catch (RuntimeException e) {
            status = "Tersambung. Speaker HP tidak bisa disenyapkan.";
        }
    }

    /** Kembalikan volume semula, kecuali pengguna sudah mengubahnya sendiri. */
    private void restoreVolume() {
        if (oldVolume < 0) return;
        try {
            AudioManager a = (AudioManager) getSystemService(AUDIO_SERVICE);
            if (a.getStreamVolume(AudioManager.STREAM_MUSIC) == 0) {
                a.setStreamVolume(AudioManager.STREAM_MUSIC, oldVolume, 0);
            }
        } catch (RuntimeException ignored) {
        }
        oldVolume = -1;
    }

    /** Satu-satunya jalan menulis paket; dipakai thread video dan suara. */
    synchronized void write(int type, byte[] data) throws IOException {
        out.writeByte(type);
        out.writeInt(data.length);
        out.write(data);
        out.flush();
    }

    /** Ukuran video mengikuti layar saat ini, sisi terpanjang maksimal MAX_SIDE, kelipatan 16. */
    private int[] videoSize() {
        DisplayMetrics m = new DisplayMetrics();
        ((DisplayManager) getSystemService(DISPLAY_SERVICE)).getDisplay(Display.DEFAULT_DISPLAY).getRealMetrics(m);
        float scale = Math.min(1f, (float) MAX_SIDE / Math.max(m.widthPixels, m.heightPixels));
        return new int[]{
                Math.round(m.widthPixels * scale) / 16 * 16,
                Math.round(m.heightPixels * scale) / 16 * 16,
                m.densityDpi,
                m.widthPixels,
                m.heightPixels};
    }

    private void mirror(String host, String code) throws IOException {
        Socket s = new Socket();
        socket = s;
        VirtualDisplay display = null;
        AudioRecord record = null;
        Thread audio = null;
        try {
            if (stop) return;
            s.connect(new InetSocketAddress(host, PORT), 5000);
            s.setTcpNoDelay(true);
            s.setSoTimeout(10000);
            out = new DataOutputStream(new BufferedOutputStream(s.getOutputStream(), 65536));
            out.writeBytes("HPM1" + code);
            out.flush();
            if (s.getInputStream().read() != 1) throw new IOException("kode salah");
            status = "Tersambung. Layar sedang dikirim.";
            if (wantAudio && Build.VERSION.SDK_INT >= 29) {
                try {
                    record = AudioSender.open(projection);
                    audio = AudioSender.start(record, this);
                    status = "Tersambung. Layar dan suara sedang dikirim.";
                    if (wantMute) mutePhone();
                } catch (Exception e) {
                    Throwable cause = e.getCause() != null ? e.getCause() : e;
                    status = "Tersambung tanpa suara: " + cause.getMessage();
                }
            }

            while (!stop) {
                int[] size = videoSize();
                MediaCodec codec = MediaCodec.createEncoderByType("video/avc");
                Surface surface = null;
                try {
                    MediaFormat f = MediaFormat.createVideoFormat("video/avc", size[0], size[1]);
                    f.setInteger(MediaFormat.KEY_COLOR_FORMAT, MediaCodecInfo.CodecCapabilities.COLOR_FormatSurface);
                    f.setInteger(MediaFormat.KEY_BIT_RATE, 6000000);
                    f.setInteger(MediaFormat.KEY_FRAME_RATE, 30);
                    f.setInteger(MediaFormat.KEY_I_FRAME_INTERVAL, 1);
                    // tetap kirim frame walau layar diam
                    f.setLong("repeat-previous-frame-after", 100000);
                    codec.configure(f, null, null, MediaCodec.CONFIGURE_FLAG_ENCODE);
                    surface = codec.createInputSurface();
                    codec.start();
                    if (display == null) {
                        display = projection.createVirtualDisplay("hpmirror", size[0], size[1], size[2],
                                DisplayManager.VIRTUAL_DISPLAY_FLAG_AUTO_MIRROR, surface, null, null);
                    } else {
                        display.resize(size[0], size[1], size[2]);
                        display.setSurface(surface);
                    }
                    write(TYPE_SCREEN, ByteBuffer.allocate(8).putInt(size[3]).putInt(size[4]).array());
                    send(codec, size);
                    if (display != null) display.setSurface(null);
                } finally {
                    codec.release();
                    if (surface != null) surface.release();
                }
            }
        } finally {
            restoreVolume();
            if (record != null) {
                if (audio != null) audio.interrupt();
                try {
                    record.stop(); // membuat read() kembali
                    if (audio != null) audio.join(1000);
                } catch (Exception ignored) {
                }
                record.release();
            }
            if (display != null) display.release();
            close(s);
        }
    }

    /** Mengirim frame sampai dihentikan atau layar diputar. */
    private void send(MediaCodec codec, int[] size) throws IOException {
        MediaCodec.BufferInfo info = new MediaCodec.BufferInfo();
        long nextCheck = 0;
        while (!stop) {
            long now = System.currentTimeMillis();
            if (now >= nextCheck) {
                nextCheck = now + 500;
                int[] current = videoSize();
                if (current[3] != size[3] || current[4] != size[4]) return;
            }
            int i = codec.dequeueOutputBuffer(info, 100000);
            if (i < 0) continue;
            if (info.size > 0) {
                ByteBuffer b = codec.getOutputBuffers()[i];
                b.limit(info.offset + info.size);
                b.position(info.offset);
                byte[] data = new byte[info.size];
                b.get(data);
                int type = (info.flags & MediaCodec.BUFFER_FLAG_CODEC_CONFIG) != 0 ? TYPE_CONFIG
                        : (info.flags & MediaCodec.BUFFER_FLAG_KEY_FRAME) != 0 ? TYPE_KEY : TYPE_DELTA;
                write(type, data);
            }
            codec.releaseOutputBuffer(i, false);
        }
    }
}

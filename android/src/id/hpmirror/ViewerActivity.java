package id.hpmirror;

import android.app.Activity;
import android.graphics.Color;
import android.media.AudioFormat;
import android.media.AudioManager;
import android.media.AudioTrack;
import android.media.MediaCodec;
import android.media.MediaFormat;
import android.os.Bundle;
import android.view.Gravity;
import android.view.Surface;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.view.View;
import android.view.WindowManager;
import android.widget.FrameLayout;
import android.widget.TextView;

import java.io.BufferedInputStream;
import java.io.DataInputStream;
import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.net.Socket;
import java.nio.ByteBuffer;

/**
 * Menampilkan layar komputer di HP: terhubung ke Mirror di komputer (awalan "HPV1" + kode),
 * menerima video H.264 dan suara PCM, lalu memutarnya.
 */
public class ViewerActivity extends Activity implements SurfaceHolder.Callback {
    private static final int PORT = 47800;
    private static final String WAIT = "Menunggu komputer membagikan layar...\nDi komputer: tab \"Komputer \u2192 HP\", lalu \"Bagikan layar\".";

    private FrameLayout root;
    private SurfaceView surface;
    private TextView message;
    private String host, code;
    private int videoW = 16, videoH = 9;
    private Worker worker;

    @Override
    protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        host = getIntent().getStringExtra("host");
        code = getIntent().getStringExtra("code");
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        setVolumeControlStream(AudioManager.STREAM_MUSIC);

        root = new FrameLayout(this);
        root.setBackgroundColor(Color.BLACK);
        surface = new SurfaceView(this);
        surface.getHolder().addCallback(this);
        root.addView(surface, new FrameLayout.LayoutParams(1, 1, Gravity.CENTER));
        message = new TextView(this);
        message.setTextColor(Color.WHITE);
        message.setGravity(Gravity.CENTER);
        message.setTextSize(16);
        int pad = (int) (24 * getResources().getDisplayMetrics().density);
        message.setPadding(pad, pad, pad, pad);
        message.setText("Menyambung ke komputer...");
        root.addView(message, new FrameLayout.LayoutParams(
                FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT, Gravity.CENTER));
        root.addOnLayoutChangeListener(new View.OnLayoutChangeListener() {
            public void onLayoutChange(View v, int l, int t, int r, int b, int ol, int ot, int or, int ob) {
                if (r - l != or - ol || b - t != ob - ot) fit();
            }
        });
        setContentView(root);
        immersive();
    }

    private void immersive() {
        getWindow().getDecorView().setSystemUiVisibility(View.SYSTEM_UI_FLAG_FULLSCREEN
                | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION | View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
                | View.SYSTEM_UI_FLAG_LAYOUT_STABLE | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION);
    }

    @Override
    public void onWindowFocusChanged(boolean focus) {
        super.onWindowFocusChanged(focus);
        if (focus) immersive();
    }

    /** Menyesuaikan ukuran gambar dengan perbandingan layar komputer, di tengah, tanpa meregang. */
    private void fit() {
        int cw = root.getWidth(), ch = root.getHeight();
        if (cw == 0 || ch == 0) return;
        float s = Math.min(cw / (float) videoW, ch / (float) videoH);
        surface.setLayoutParams(new FrameLayout.LayoutParams(
                Math.max(1, (int) (videoW * s)), Math.max(1, (int) (videoH * s)), Gravity.CENTER));
    }

    private void setMessage(final String text) {
        runOnUiThread(new Runnable() {
            public void run() {
                if (text == null) {
                    message.setVisibility(View.GONE);
                } else {
                    message.setText(text);
                    message.setVisibility(View.VISIBLE);
                }
            }
        });
    }

    private void setVideoSize(final int w, final int h) {
        runOnUiThread(new Runnable() {
            public void run() {
                videoW = w;
                videoH = h;
                fit();
            }
        });
    }

    @Override
    public void surfaceCreated(SurfaceHolder holder) {
        stopWorker();
        worker = new Worker(holder.getSurface());
        worker.start();
    }

    @Override
    public void surfaceChanged(SurfaceHolder holder, int format, int w, int h) {
    }

    @Override
    public void surfaceDestroyed(SurfaceHolder holder) {
        stopWorker();
    }

    private void stopWorker() {
        if (worker == null) return;
        worker.shutdown();
        try {
            worker.join(1500);
        } catch (InterruptedException ignored) {
        }
        worker = null;
    }

    @Override
    protected void onDestroy() {
        stopWorker();
        super.onDestroy();
    }

    private static class WrongCode extends IOException {
    }

    private class Worker extends Thread {
        private final Surface target;
        private volatile boolean stop;
        private volatile Socket socket;
        private MediaCodec codec;
        private AudioTrack track;
        private int w = 1280, h = 720;
        private boolean needKey = true;
        private long pts;

        Worker(Surface s) {
            target = s;
        }

        void shutdown() {
            stop = true;
            try {
                Socket s = socket;
                if (s != null) s.close();
            } catch (IOException ignored) {
            }
            interrupt();
        }

        @Override
        public void run() {
            while (!stop) {
                try {
                    session();
                } catch (WrongCode e) {
                    setMessage("Kode salah. Periksa kode 6 angka di komputer, lalu buka layar ini lagi.");
                    return;
                } catch (IOException e) {
                    if (stop) break;
                    setMessage("Menyambung ke komputer...\nPastikan aplikasi Mirror terbuka di komputer\ndan alamat IP / mode sambungan benar.");
                } catch (RuntimeException e) {
                    if (stop) break;
                    setMessage("Terjadi kesalahan: " + e);
                } finally {
                    releaseCodec();
                    releaseAudio();
                    try {
                        Socket s = socket;
                        if (s != null) s.close();
                    } catch (IOException ignored) {
                    }
                    socket = null;
                }
                try {
                    Thread.sleep(2000);
                } catch (InterruptedException e) {
                    break;
                }
            }
        }

        private void session() throws IOException {
            Socket s = new Socket();
            socket = s;
            if (stop) throw new IOException("stop");
            s.connect(new InetSocketAddress(host, PORT), 5000);
            s.setSoTimeout(15000); // komputer mengirim "ping" tiap 5 detik
            s.setTcpNoDelay(true);
            OutputStream out = s.getOutputStream();
            InputStream raw = new BufferedInputStream(s.getInputStream(), 1 << 16);
            out.write(("HPV1" + code).getBytes("US-ASCII"));
            out.flush();
            int reply = raw.read();
            if (reply < 0) throw new EOFException();
            if (reply != 1) throw new WrongCode();
            needKey = true;
            setMessage(WAIT);
            DataInputStream in = new DataInputStream(raw);
            byte[] head = new byte[5];
            while (!stop) {
                in.readFully(head);
                int type = head[0] & 255;
                int len = ((head[1] & 255) << 24) | ((head[2] & 255) << 16) | ((head[3] & 255) << 8) | (head[4] & 255);
                if (len < 0 || len > (8 << 20)) throw new IOException("paket tidak sah");
                byte[] p = new byte[len];
                in.readFully(p);
                try {
                    handle(type, p);
                } catch (RuntimeException e) { // dekoder rusak: mulai lagi dari keyframe berikutnya
                    releaseCodec();
                    needKey = true;
                }
            }
        }

        private void handle(int type, byte[] p) {
            switch (type) {
                case 0:
                    releaseCodec();
                    needKey = true;
                    setMessage(WAIT);
                    break;
                case 4:
                    if (p.length >= 8) {
                        w = be32(p, 0);
                        h = be32(p, 4);
                        releaseCodec();
                        needKey = true;
                        setVideoSize(w, h);
                    }
                    break;
                case 2:
                    feed(p, true);
                    break;
                case 3:
                    feed(p, false);
                    break;
                case 5:
                    playAudio(p);
                    break;
                default: // 6 = ping
                    break;
            }
        }

        private int be32(byte[] b, int o) {
            return ((b[o] & 255) << 24) | ((b[o + 1] & 255) << 16) | ((b[o + 2] & 255) << 8) | (b[o + 3] & 255);
        }

        // ---- video ----

        private void feed(byte[] p, boolean key) {
            if (key) {
                if (codec == null) createCodec(p);
                needKey = false;
            } else if (codec == null || needKey) {
                return;
            }
            MediaCodec c = codec;
            if (c == null) return;
            int i = c.dequeueInputBuffer(20000);
            if (i < 0) {
                drain(c);
                i = c.dequeueInputBuffer(20000);
            }
            if (i < 0) { // decoder kewalahan: buang sampai keyframe berikutnya
                needKey = true;
                return;
            }
            ByteBuffer b = c.getInputBuffer(i);
            if (b == null || p.length > b.capacity()) {
                c.queueInputBuffer(i, 0, 0, pts, 0);
                needKey = true;
                return;
            }
            b.clear();
            b.put(p);
            pts += 33333;
            c.queueInputBuffer(i, 0, p.length, pts, key ? MediaCodec.BUFFER_FLAG_KEY_FRAME : 0);
            drain(c);
        }

        private void drain(MediaCodec c) {
            MediaCodec.BufferInfo info = new MediaCodec.BufferInfo();
            for (;;) {
                int o = c.dequeueOutputBuffer(info, 0);
                if (o >= 0) {
                    c.releaseOutputBuffer(o, true);
                } else if (o == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED || o == MediaCodec.INFO_OUTPUT_BUFFERS_CHANGED) {
                    continue;
                } else {
                    return;
                }
            }
        }

        /** Mengambil SPS (jenis 7) dan PPS (jenis 8) dari keyframe berformat Annex-B. */
        private void createCodec(byte[] p) {
            byte[] sps = null, pps = null;
            int n = p.length;
            int i = 0;
            while (i + 3 < n) {
                int sc = startCode(p, i);
                if (sc == 0) {
                    i++;
                    continue;
                }
                int begin = i + sc, end = begin;
                while (end + 3 < n && startCode(p, end) == 0) end++;
                if (end + 3 >= n) end = n;
                int type = p[begin] & 31;
                if (type == 7 && sps == null) sps = prefixed(p, begin, end);
                if (type == 8 && pps == null) pps = prefixed(p, begin, end);
                i = end;
            }
            if (sps == null || pps == null) return; // tunggu keyframe berikutnya
            try {
                MediaFormat f = MediaFormat.createVideoFormat("video/avc", w, h);
                f.setByteBuffer("csd-0", ByteBuffer.wrap(sps));
                f.setByteBuffer("csd-1", ByteBuffer.wrap(pps));
                f.setInteger(MediaFormat.KEY_MAX_INPUT_SIZE, 2 << 20);
                f.setInteger("low-latency", 1); // Android 11 ke atas; yang lain mengabaikan
                MediaCodec c = MediaCodec.createDecoderByType("video/avc");
                try {
                    c.configure(f, target, null, 0);
                    c.start();
                } catch (RuntimeException e) {
                    c.release();
                    throw e;
                }
                codec = c;
                pts = 0;
                setMessage(null);
            } catch (Exception e) {
                setMessage("Gagal membuka dekoder video: " + e.getMessage());
            }
        }

        private int startCode(byte[] b, int i) {
            if (i + 3 < b.length && b[i] == 0 && b[i + 1] == 0) {
                if (b[i + 2] == 1) return 3;
                if (b[i + 2] == 0 && b[i + 3] == 1) return 4;
            }
            return 0;
        }

        private byte[] prefixed(byte[] p, int begin, int end) {
            byte[] r = new byte[4 + end - begin];
            r[3] = 1;
            System.arraycopy(p, begin, r, 4, end - begin);
            return r;
        }

        private void releaseCodec() {
            MediaCodec c = codec;
            codec = null;
            if (c == null) return;
            try {
                c.stop();
            } catch (RuntimeException ignored) {
            }
            c.release();
        }

        // ---- suara ----

        private void playAudio(byte[] p) {
            if (track == null) {
                int min = AudioTrack.getMinBufferSize(48000, AudioFormat.CHANNEL_OUT_STEREO, AudioFormat.ENCODING_PCM_16BIT);
                track = new AudioTrack(AudioManager.STREAM_MUSIC, 48000, AudioFormat.CHANNEL_OUT_STEREO,
                        AudioFormat.ENCODING_PCM_16BIT, Math.max(min, 48000 * 4 * 2 / 5), AudioTrack.MODE_STREAM);
                track.play();
            }
            // tidak memblokir: kelebihan dibuang supaya video tidak ikut tertahan
            track.write(ByteBuffer.wrap(p), p.length, AudioTrack.WRITE_NON_BLOCKING);
        }

        private void releaseAudio() {
            AudioTrack t = track;
            track = null;
            if (t == null) return;
            try {
                t.stop();
            } catch (RuntimeException ignored) {
            }
            t.release();
        }
    }
}

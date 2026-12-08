package id.hpmirror;

import android.media.AudioFormat;
import android.media.AudioRecord;
import android.media.projection.MediaProjection;

import java.util.Arrays;

/**
 * Menangkap suara media/game HP (Android 10+).
 * API-nya dipanggil lewat reflection karena aplikasi dikompilasi dengan SDK lama.
 */
final class AudioSender {
    private static final int RATE = 48000;

    static AudioRecord open(MediaProjection projection) throws Exception {
        Class<?> builderClass = Class.forName("android.media.AudioPlaybackCaptureConfiguration$Builder");
        Object builder = builderClass.getConstructor(MediaProjection.class).newInstance(projection);
        // USAGE_UNKNOWN, USAGE_MEDIA, USAGE_GAME
        for (int usage : new int[]{0, 1, 14}) {
            builderClass.getMethod("addMatchingUsage", int.class).invoke(builder, usage);
        }
        Object config = builderClass.getMethod("build").invoke(builder);

        AudioRecord.Builder record = new AudioRecord.Builder();
        record.setAudioFormat(new AudioFormat.Builder()
                .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                .setSampleRate(RATE)
                .setChannelMask(AudioFormat.CHANNEL_IN_STEREO)
                .build());
        record.setBufferSizeInBytes(Math.max(16384,
                AudioRecord.getMinBufferSize(RATE, AudioFormat.CHANNEL_IN_STEREO, AudioFormat.ENCODING_PCM_16BIT)));
        AudioRecord.Builder.class
                .getMethod("setAudioPlaybackCaptureConfig", Class.forName("android.media.AudioPlaybackCaptureConfiguration"))
                .invoke(record, config);
        return record.build();
    }

    /** Mengirim potongan 20 ms sampai perekaman dihentikan atau koneksi putus. */
    static Thread start(final AudioRecord record, final MirrorService service) {
        record.startRecording();
        Thread t = new Thread() {
            @Override
            public void run() {
                byte[] chunk = new byte[RATE / 50 * 4];
                try {
                    while (!isInterrupted()) {
                        int n = record.read(chunk, 0, chunk.length);
                        if (n <= 0) return;
                        service.write(MirrorService.TYPE_AUDIO, Arrays.copyOf(chunk, n));
                    }
                } catch (Exception ignored) {
                    // koneksi putus ditangani oleh thread video
                }
            }
        };
        t.start();
        return t;
    }
}

package id.hpmirror;

import android.app.Activity;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.media.projection.MediaProjectionManager;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.text.InputType;
import android.view.View;
import android.widget.*;

public class MainActivity extends Activity {
    private static final int REQUEST_CAPTURE = 1, REQUEST_AUDIO = 2;
    private CheckBox sound, mute;
    private RadioButton wifi, usb;
    private EditText ip, code;
    private Button button;
    private TextView status;
    private final Handler handler = new Handler();

    private final Runnable refresh = new Runnable() {
        public void run() {
            status.setText(MirrorService.status);
            button.setText(MirrorService.running ? "Berhenti" : "Mulai");
            handler.postDelayed(this, 500);
        }
    };

    @Override
    protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        SharedPreferences prefs = getPreferences(MODE_PRIVATE);
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        int pad = (int) (24 * getResources().getDisplayMetrics().density);
        box.setPadding(pad, pad, pad, pad);

        RadioGroup group = new RadioGroup(this);
        wifi = new RadioButton(this);
        wifi.setText("Wi-Fi (atau USB tethering)");
        wifi.setId(1);
        usb = new RadioButton(this);
        usb.setText("Kabel USB (USB debugging)");
        usb.setId(2);
        group.addView(wifi);
        group.addView(usb);
        box.addView(group);

        ip = field("Alamat IP komputer, mis. 192.168.1.10", InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
        ip.setText(prefs.getString("ip", ""));
        code = field("Kode 6 angka di komputer", InputType.TYPE_CLASS_NUMBER);
        box.addView(ip);
        box.addView(code);

        group.setOnCheckedChangeListener(new RadioGroup.OnCheckedChangeListener() {
            public void onCheckedChanged(RadioGroup g, int id) {
                int v = id == 1 ? View.VISIBLE : View.GONE;
                ip.setVisibility(v);
                code.setVisibility(v);
            }
        });
        group.check(prefs.getBoolean("usb", false) ? 2 : 1);

        sound = new CheckBox(this);
        sound.setText("Kirim suara (Android 10 ke atas)");
        sound.setEnabled(Build.VERSION.SDK_INT >= 29);
        sound.setChecked(Build.VERSION.SDK_INT >= 29 && prefs.getBoolean("audio", true));
        box.addView(sound);
        mute = new CheckBox(this);
        mute.setText("Senyapkan speaker HP (suara di komputer saja)");
        mute.setEnabled(Build.VERSION.SDK_INT >= 29);
        mute.setChecked(Build.VERSION.SDK_INT >= 29 && prefs.getBoolean("mute", true));
        box.addView(mute);

        button = new Button(this);
        button.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) {
                toggle();
            }
        });
        box.addView(button);
        status = new TextView(this);
        box.addView(status);

        ScrollView scroll = new ScrollView(this);
        scroll.addView(box);
        setContentView(scroll);
    }

    private EditText field(String hint, int type) {
        EditText e = new EditText(this);
        e.setHint(hint);
        e.setInputType(type);
        e.setSingleLine(true);
        return e;
    }

    private void toggle() {
        if (MirrorService.running) {
            stopService(new Intent(this, MirrorService.class));
            return;
        }
        if (wifi.isChecked() && (ip.getText().toString().trim().isEmpty() || code.length() != 6)) {
            Toast.makeText(this, "Isi alamat IP dan kode 6 angka", Toast.LENGTH_SHORT).show();
            return;
        }
        getPreferences(MODE_PRIVATE).edit()
                .putString("ip", ip.getText().toString().trim())
                .putBoolean("usb", usb.isChecked())
                .putBoolean("audio", sound.isChecked())
                .putBoolean("mute", mute.isChecked()).apply();
        if (sound.isChecked() && Build.VERSION.SDK_INT >= 23
                && checkSelfPermission(android.Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[]{android.Manifest.permission.RECORD_AUDIO}, REQUEST_AUDIO);
            return;
        }
        askCapture();
    }

    /** Ditolak pun tetap lanjut, hanya tanpa suara. */
    @Override
    public void onRequestPermissionsResult(int request, String[] permissions, int[] results) {
        if (request != REQUEST_AUDIO) return;
        if (results.length == 0 || results[0] != PackageManager.PERMISSION_GRANTED) sound.setChecked(false);
        askCapture();
    }

    private void askCapture() {
        MediaProjectionManager m = (MediaProjectionManager) getSystemService(MEDIA_PROJECTION_SERVICE);
        startActivityForResult(m.createScreenCaptureIntent(), REQUEST_CAPTURE);
    }

    @Override
    protected void onActivityResult(int request, int result, Intent data) {
        if (request != REQUEST_CAPTURE) return;
        if (result != RESULT_OK) {
            MirrorService.status = "Izin rekam layar ditolak";
            return;
        }
        boolean viaUsb = usb.isChecked();
        startService(new Intent(this, MirrorService.class)
                .putExtra("host", viaUsb ? "127.0.0.1" : ip.getText().toString().trim())
                .putExtra("code", viaUsb ? "000000" : code.getText().toString())
                .putExtra("result", result)
                .putExtra("audio", sound.isChecked())
                .putExtra("mute", mute.isChecked())
                .putExtra("data", data));
    }

    @Override
    protected void onResume() {
        super.onResume();
        handler.post(refresh);
    }

    @Override
    protected void onPause() {
        handler.removeCallbacks(refresh);
        super.onPause();
    }
}

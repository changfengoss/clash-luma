package app.luma.client;

import android.app.Activity;
import android.app.Dialog;
import android.graphics.*;
import android.graphics.drawable.GradientDrawable;
import android.hardware.camera2.*;
import android.hardware.camera2.params.StreamConfigurationMap;
import android.media.Image;
import android.media.ImageReader;
import android.os.*;
import android.util.Base64;
import android.util.Size;
import android.view.*;
import android.webkit.WebView;
import android.widget.*;
import java.nio.ByteBuffer;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.function.Consumer;
import org.json.JSONArray;
import org.json.JSONObject;

// A short-lived, rear-camera-only preview. The WebView never receives camera
// permission, audio, file access or a general-purpose camera interface.
final class QrCamera implements TextureView.SurfaceTextureListener {
    static final String UNAVAILABLE = "{\"error\":\"相机不可用，请改用选图\"}";
    private final Activity host;
    private final WebView web;
    private final Consumer<String> done;
    private final Dialog dialog;
    private final TextureView preview;
    private final Handler main = new Handler(Looper.getMainLooper());
    private final LinkedHashMap<String, JSONObject> candidates = new LinkedHashMap<>();
    private final Runnable settle = this::finishCodes;
    private final HandlerThread frames = new HandlerThread("LumaQR");
    private CameraDevice camera;
    private CameraCaptureSession session;
    private Surface surface;
    private ImageReader reader;
    private Size size;
    private int sensor;
    private volatile boolean closed, decoding;
    private long lastFrame;

    QrCamera(Activity host, WebView web, Consumer<String> done) {
        this.host = host;
        this.web = web;
        this.done = done;
        dialog = new Dialog(host, android.R.style.Theme_Material_Light_NoActionBar_Fullscreen);
        dialog.setOnCancelListener(d -> complete("{}"));
        boolean english = Privacy.english(host);
        int gap = Math.round(18 * host.getResources().getDisplayMetrics().density);
        LinearLayout column = new LinearLayout(host);
        column.setOrientation(LinearLayout.VERTICAL);
        column.setGravity(Gravity.CENTER);
        column.setPadding(gap, gap, gap, gap);
        column.setBackgroundColor(0xff131521);
        TextView label = new TextView(host);
        label.setText(english ? "Fit the QR codes in the frame and hold still" : "将二维码放入框内，保持稳定");
        label.setTextColor(Color.WHITE);
        label.setGravity(Gravity.CENTER);
        label.setTextSize(18);
        column.addView(label);
        FrameLayout square = new FrameLayout(host) {
            @Override protected void onMeasure(int w, int h) {
                int side = Math.min(MeasureSpec.getSize(w), MeasureSpec.getSize(h));
                int exact = MeasureSpec.makeMeasureSpec(side, MeasureSpec.EXACTLY);
                super.onMeasure(exact, exact);
            }
        };
        LinearLayout.LayoutParams box = new LinearLayout.LayoutParams(-1, 0, 1);
        box.setMargins(0, gap, 0, gap);
        column.addView(square, box);
        preview = new TextureView(host);
        preview.setSurfaceTextureListener(this);
        square.addView(preview);
        GradientDrawable frame = new GradientDrawable();
        frame.setStroke(Math.max(2, gap / 9), 0xffa69aff);
        square.setForeground(frame);
        Button exit = new Button(host);
        exit.setText(english ? "Cancel" : "取消");
        exit.setTextColor(Color.WHITE);
        exit.setBackgroundColor(0xff5847d8);
        exit.setOnClickListener(v -> complete("{}"));
        column.addView(exit, new LinearLayout.LayoutParams(-1, -2));
        dialog.setContentView(column);
    }

    void show() {
        frames.start();
        dialog.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        dialog.show();
    }

    private void complete(String response) {
        if (!closed) done.accept(response);
    }

    void close() {
        closed = true;
        main.removeCallbacks(settle);
        candidates.clear();
        preview.setSurfaceTextureListener(null);
        if (session != null) session.close();
        if (camera != null) camera.close();
        if (surface != null) surface.release();
        if (reader != null) {
            // Serialize release with any outstanding access to a plane buffer.
            ImageReader current = reader;
            current.setOnImageAvailableListener(null, null);
            new Handler(frames.getLooper()).post(current::close);
        }
        frames.quitSafely();
        dialog.dismiss();
    }

    @Override public void onSurfaceTextureAvailable(SurfaceTexture texture, int w, int h) {
        if (closed) return;
        try {
            CameraManager manager = host.getSystemService(CameraManager.class);
            for (String id : manager.getCameraIdList()) {
                CameraCharacteristics c = manager.getCameraCharacteristics(id);
                if (!Integer.valueOf(CameraCharacteristics.LENS_FACING_BACK)
                        .equals(c.get(CameraCharacteristics.LENS_FACING))) continue;
                StreamConfigurationMap map = c.get(CameraCharacteristics.SCALER_STREAM_CONFIGURATION_MAP);
                if (map == null) continue;
                // Use a matching, modestly sized stream for both outputs.
                int best = Integer.MAX_VALUE;
                for (Size candidate : map.getOutputSizes(ImageFormat.YUV_420_888)) {
                    int x = candidate.getWidth(), y = candidate.getHeight();
                    if (x > 1280 || y > 960 || Math.min(x, y) < 320 ||
                            !Arrays.asList(map.getOutputSizes(SurfaceTexture.class)).contains(candidate)) continue;
                    int score = Math.abs(x - 1280) + Math.abs(y - 720);
                    if (score < best) { best = score; size = candidate; }
                }
                if (size == null) continue;
                sensor = c.get(CameraCharacteristics.SENSOR_ORIENTATION);
                texture.setDefaultBufferSize(size.getWidth(), size.getHeight());
                transform(w, h);
                surface = new Surface(texture);
                reader = ImageReader.newInstance(size.getWidth(), size.getHeight(), ImageFormat.YUV_420_888, 2);
                reader.setOnImageAvailableListener(this::sample, new Handler(frames.getLooper()));
                manager.openCamera(id, new CameraDevice.StateCallback() {
                    @Override public void onOpened(CameraDevice device) {
                        if (closed) { device.close(); return; }
                        camera = device;
                        startPreview();
                    }
                    @Override public void onDisconnected(CameraDevice device) { device.close(); complete(UNAVAILABLE); }
                    @Override public void onError(CameraDevice device, int error) { device.close(); complete(UNAVAILABLE); }
                }, main);
                return;
            }
        } catch (CameraAccessException | RuntimeException e) { /* fallback to the picker */ }
        complete(UNAVAILABLE);
    }

    private void transform(int w, int h) {
        if (size == null) return;
        int rotation = host.getWindowManager().getDefaultDisplay().getRotation() * 90;
        float ratio = (float) size.getWidth() / size.getHeight();
        Matrix matrix = new Matrix();
        boolean vertical = sensor % 180 != 0;
        matrix.setScale(vertical ? 1 : ratio, vertical ? ratio : 1, w / 2f, h / 2f);
        matrix.postRotate(-rotation, w / 2f, h / 2f);
        preview.setTransform(matrix);
    }

    @Override public void onSurfaceTextureSizeChanged(SurfaceTexture t, int w, int h) { transform(w, h); }
    @Override public boolean onSurfaceTextureDestroyed(SurfaceTexture t) { complete("{}"); return true; }
    @Override public void onSurfaceTextureUpdated(SurfaceTexture t) {}

    private void startPreview() {
        try {
            Surface yuv = reader.getSurface();
            CaptureRequest.Builder request = camera.createCaptureRequest(CameraDevice.TEMPLATE_PREVIEW);
            request.addTarget(surface);
            request.addTarget(yuv);
            camera.createCaptureSession(Arrays.asList(surface, yuv), new CameraCaptureSession.StateCallback() {
                @Override public void onConfigured(CameraCaptureSession active) {
                    if (closed) { active.close(); return; }
                    session = active;
                    try { active.setRepeatingRequest(request.build(), null, main); }
                    catch (CameraAccessException | RuntimeException e) { complete(UNAVAILABLE); }
                }
                @Override public void onConfigureFailed(CameraCaptureSession failed) { complete(UNAVAILABLE); }
            }, main);
        } catch (CameraAccessException | RuntimeException e) { complete(UNAVAILABLE); }
    }

    // Sample the central square from the luminance plane, without JPEG encoding,
    // disk storage or queuing frames behind a slow decoder.
    private void sample(ImageReader input) {
        if (closed) return;
        try (Image image = input.acquireLatestImage()) {
            long now = SystemClock.elapsedRealtime();
            if (image == null || closed || decoding || now - lastFrame < 300) return;
            lastFrame = now;
            Image.Plane y = image.getPlanes()[0];
            ByteBuffer buf = y.getBuffer();
            int side = Math.min(720, Math.min(image.getWidth(), image.getHeight()));
            int left = (image.getWidth() - side) / 2, top = (image.getHeight() - side) / 2;
            byte[] square = new byte[side * side];
            int offset = buf.position() + top * y.getRowStride() + left;
            for (int row = 0; row < side; row++) {
                buf.position(offset + row * y.getRowStride());
                buf.get(square, row * side, side);
            }
            decoding = true;
            String base64 = Base64.encodeToString(square, Base64.NO_WRAP);
            main.post(() -> decode(base64, side));
        } catch (RuntimeException e) { main.post(() -> complete(UNAVAILABLE)); }
    }

    private void decode(String pixels, int side) {
        if (closed) return;
        // Map the rear sensor's square crop into the orientation of the preview.
        int display = host.getWindowManager().getDefaultDisplay().getRotation() * 90;
        int rotation = (sensor - display + 360) % 360;
        web.evaluateJavascript("window.lumaDecodeQR && window.lumaDecodeQR('" + pixels + "'," + side + "," + rotation + ")", json -> {
            if (closed) return;
            decoding = false;
            try {
                if (json == null || "null".equals(json)) return;
                JSONArray codes = new JSONArray(json);
                for (int i = 0; i < codes.length() && candidates.size() < 12; i++) {
                    JSONObject item = codes.getJSONObject(i);
                    String code = item.getString("code").trim();
                    if (code.isEmpty() || candidates.containsKey(code)) continue;
                    // Include nearby symbols that come into focus one frame later.
                    if (candidates.isEmpty()) main.postDelayed(settle, 500);
                    candidates.put(code, item);
                }
            } catch (org.json.JSONException invalid) { complete(UNAVAILABLE); }
        });
    }

    private void finishCodes() {
        if (closed) return;
        try {
            complete(new JSONObject().put("codes", new JSONArray(candidates.values())).toString());
        } catch (org.json.JSONException invalid) { complete(UNAVAILABLE); }
    }
}

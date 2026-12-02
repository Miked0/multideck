package io.pim.celular;

import android.app.Activity;
import android.content.SharedPreferences;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.webkit.JavascriptInterface;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;

import org.json.JSONObject;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.regex.Pattern;

/**
 * App do SID Multideck: uma janela (WebView) com a tela de controle servida pelo próprio Multi no PC.
 * Sem PC pareado, mostra a tela de pareamento (assets/parear.html). O token fica só neste celular.
 */
public class MainActivity extends Activity {
    private static final String PREFS = "pim";
    private static final Pattern TOKEN = Pattern.compile("^[0-9a-f]{64}$");
    private WebView web;
    private SharedPreferences prefs;
    private final Handler ui = new Handler(Looper.getMainLooper());

    @Override
    protected void onCreate(Bundle b) {
        super.onCreate(b);
        prefs = getSharedPreferences(PREFS, MODE_PRIVATE);
        web = new WebView(this);
        web.setBackgroundColor(Color.parseColor("#0E0A16"));
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setCacheMode(WebSettings.LOAD_NO_CACHE);
        web.setWebChromeClient(new WebChromeClient());
        web.setWebViewClient(new Cliente());
        web.addJavascriptInterface(new Ponte(), "PimApp");
        setContentView(web);
        abrir();
    }

    /** endereço base salvo, ex.: http://100.70.1.2:8787 ("" se não pareado) */
    private String base() {
        return prefs.getString("base", "");
    }

    private void abrir() {
        String base = base(), tok = prefs.getString("token", "");
        if (base.isEmpty() || !TOKEN.matcher(tok).matches()) {
            web.loadUrl("file:///android_asset/parear.html");
        } else {
            web.loadUrl(base + "/#t=" + tok);
        }
    }

    private boolean ehDoPC(Uri u) {
        String base = base();
        return !base.isEmpty() && u != null && u.toString().startsWith(base + "/");
    }

    private class Cliente extends WebViewClient {
        @Override
        public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
            Uri u = r.getUrl();
            // só a tela do PC e as telas do próprio app abrem aqui dentro
            return !(ehDoPC(u) || "file".equals(u.getScheme()));
        }

        @Override
        public void onReceivedError(WebView v, WebResourceRequest r, WebResourceError e) {
            if (r.isForMainFrame() && ehDoPC(r.getUrl())) {
                v.loadUrl("file:///android_asset/offline.html");
            }
        }
    }

    /** O que as telas (pareamento, offline e a do PC) podem pedir ao app. */
    private class Ponte {
        @JavascriptInterface
        public String endereco() {
            return base();
        }

        @JavascriptInterface
        public void tentarDeNovo() {
            ui.post(MainActivity.this::abrir);
        }

        @JavascriptInterface
        public void parearDeNovo() {
            ui.post(() -> {
                prefs.edit().remove("token").apply();
                web.loadUrl("file:///android_asset/parear.html");
            });
        }

        /** Pareia com o PC (rede feita aqui, fora da página). Responde chamando pimParearFim(ok, msg). */
        @JavascriptInterface
        public void parear(String endereco, String pin) {
            new Thread(() -> {
                String base = normalizar(endereco), msg;
                boolean ok = false;
                try {
                    if (base == null) throw new Exception("Endereço inválido. Ex.: 100.70.1.2:8787");
                    JSONObject corpo = new JSONObject();
                    corpo.put("pin", pin == null ? "" : pin.trim());
                    corpo.put("nome", (Build.MANUFACTURER + " " + Build.MODEL).trim());
                    JSONObject r = postar(base + "/api/parear", corpo.toString());
                    String tok = r.optString("token", "");
                    if (!TOKEN.matcher(tok).matches()) throw new Exception(r.optString("erro", "O PC recusou o pareamento."));
                    prefs.edit().putString("base", base).putString("token", tok).apply();
                    ok = true;
                    msg = "Pareado!";
                } catch (java.net.SocketTimeoutException | java.net.ConnectException e) {
                    msg = "O PC não respondeu. Confira o endereço, se o SID Multideck está aberto com o 📱 Celular ligado e se o Tailscale está ativo nos dois.";
                } catch (Exception e) {
                    msg = e.getMessage() == null ? "Falha ao parear." : e.getMessage();
                }
                final boolean fim = ok;
                final String texto = JSONObject.quote(msg);
                ui.post(() -> {
                    if (fim) abrir();
                    else web.evaluateJavascript("window.pimParearFim && pimParearFim(false, " + texto + ")", null);
                });
            }).start();
        }
    }

    /** "100.70.1.2:8787" → "http://100.70.1.2:8787" (só http/https, sem caminho). */
    static String normalizar(String e) {
        if (e == null) return null;
        e = e.trim();
        if (e.isEmpty()) return null;
        if (!e.matches("(?i)^https?://.*")) e = "http://" + e;
        try {
            Uri u = Uri.parse(e);
            String host = u.getHost();
            if (host == null || host.isEmpty()) return null;
            int porta = u.getPort() > 0 ? u.getPort() : 8787;
            if (host.contains(":")) host = "[" + host + "]";
            return u.getScheme().toLowerCase() + "://" + host + ":" + porta;
        } catch (Exception ex) {
            return null;
        }
    }

    private static JSONObject postar(String url, String json) throws Exception {
        HttpURLConnection c = (HttpURLConnection) new URL(url).openConnection();
        c.setConnectTimeout(8000);
        c.setReadTimeout(8000);
        c.setRequestMethod("POST");
        c.setRequestProperty("Content-Type", "application/json");
        c.setDoOutput(true);
        try (OutputStream o = c.getOutputStream()) {
            o.write(json.getBytes(StandardCharsets.UTF_8));
        }
        InputStream in = c.getResponseCode() < 400 ? c.getInputStream() : c.getErrorStream();
        ByteArrayOutputStream buf = new ByteArrayOutputStream();
        if (in != null) {
            byte[] b = new byte[4096];
            int n;
            while ((n = in.read(b)) > 0 && buf.size() < 65536) buf.write(b, 0, n);
            in.close();
        }
        c.disconnect();
        String txt = buf.toString("UTF-8");
        try {
            return new JSONObject(txt);
        } catch (Exception e) {
            throw new Exception("Resposta estranha do PC (HTTP " + c.getResponseCode() + "). É o endereço do SID Multideck?");
        }
    }

    @Override
    public void onBackPressed() {
        if (web.canGoBack()) web.goBack();
        else super.onBackPressed();
    }

    @Override
    protected void onDestroy() {
        if (web != null) web.destroy();
        super.onDestroy();
    }
}

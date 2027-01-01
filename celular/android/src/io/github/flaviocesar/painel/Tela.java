package io.github.flaviocesar.painel;

import android.Manifest;
import android.annotation.SuppressLint;
import android.app.Activity;
import android.app.AlertDialog;
import android.app.NotificationManager;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Insets;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.provider.Settings;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.webkit.CookieManager;
import android.webkit.JavascriptInterface;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebStorage;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;
import java.io.IOException;
import org.json.JSONObject;

/** A tela do painel, ou a de ligar o celular enquanto não há computador. */
public final class Tela extends Activity {
    private static final int LER = 1;
    static volatile boolean visivel;
    private FrameLayout fundo;
    private WebView web;
    private boolean ligando; // a página de ligar, que é a única com a ponte
    private String base = "";
    private String pendente = "";
    private volatile int procura; // muda a cada tela: quem procurava para outra desiste
    private boolean pareando;

    @Override protected void onCreate(Bundle b) {
        super.onCreate(b);
        fundo = new FrameLayout(this);
        fundo.setBackgroundColor(getColor(R.color.fundo));
        if (Build.VERSION.SDK_INT >= 30) {
            getWindow().setDecorFitsSystemWindows(false);
            fundo.setOnApplyWindowInsetsListener((v, i) -> {
                Insets x = i.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                v.setPadding(x.left, x.top, x.right, x.bottom);
                return WindowInsets.CONSUMED;
            });
        }
        setContentView(fundo);
        if (Build.VERSION.SDK_INT >= 30) {
            int claras = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS | WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
            getWindow().getInsetsController().setSystemBarsAppearance(claras, claras);
        }
        Tunel.aoCortar = () -> runOnUiThread(() -> {
            if (ligando && procura == 0 || isDestroyed()) return;
            esquecer();
            mostrarLigar("cortado");
        });
        if (Ligacao.existe(this)) mostrarPainel(rota(getIntent()));
        else mostrarLigar("inicio");
    }

    @Override protected void onNewIntent(Intent i) {
        super.onNewIntent(i);
        String r = rota(i);
        if (!ligando && !r.isEmpty()) web.loadUrl(base + r);
    }

    /** Outro aplicativo pode mandar qualquer coisa aqui: só passa caminho do painel. */
    private static String rota(Intent i) {
        String r = i == null ? null : i.getStringExtra("rota");
        return r != null && r.matches("/[A-Za-z0-9_/-]{0,120}") && !r.startsWith("//") ? r : "";
    }

    @Override protected void onStart() { super.onStart(); visivel = true; }
    @Override protected void onStop() { super.onStop(); visivel = false; }

    @Override protected void onResume() {
        super.onResume();
        web.onResume();
        // Ligou enquanto o Android tinha fechado esta tela.
        if (ligando && !pareando && procura == 0 && Ligacao.existe(this)) mostrarPainel("");
        Avisos.ligar(this);
    }

    @Override protected void onPause() { super.onPause(); web.onPause(); }

    @Override protected void onDestroy() {
        super.onDestroy();
        Tunel.aoCortar = () -> {};
        web.destroy();
    }

    @Override public void onBackPressed() {
        if (ligando) web.evaluateJavascript("voltar()", r -> { if (!"true".equals(r)) moveTaskToBack(true); });
        else if (web.canGoBack()) web.goBack();
        else moveTaskToBack(true);
    }

    @SuppressLint("SetJavaScriptEnabled")
    private WebView nova() {
        if (web != null) {
            fundo.removeAllViews();
            web.destroy();
        }
        web = new WebView(this);
        web.setBackgroundColor(getColor(R.color.fundo));
        web.setOverScrollMode(View.OVER_SCROLL_NEVER);
        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        fundo.addView(web, new FrameLayout.LayoutParams(-1, -1));
        return web;
    }

    // ---- painel ----

    private void mostrarPainel(String rota) {
        try {
            base = Tunel.endereco(this);
        } catch (IOException e) {
            mostrarLigar("longe");
            return;
        }
        ligando = false;
        procura = 0;
        pendente = rota;
        nova();
        web.getSettings().setUserAgentString(web.getSettings().getUserAgentString() + " PainelApp/1");
        web.setWebViewClient(new WebViewClient() {
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest p) {
                Uri u = p.getUrl();
                if (("http://" + u.getAuthority()).equals(base) && "http".equals(u.getScheme())) return false;
                if ("painel".equals(u.getScheme())) {
                    // Só vale vindo de um toque na própria tela do painel.
                    if (p.hasGesture() && p.isForMainFrame()) atalho(u.getHost());
                } else if (("https".equals(u.getScheme()) || "http".equals(u.getScheme())) && p.isForMainFrame()) {
                    abrir(new Intent(Intent.ACTION_VIEW, u).addCategory(Intent.CATEGORY_BROWSABLE));
                }
                return true;
            }
            @Override public void onReceivedError(WebView v, WebResourceRequest p, WebResourceError e) {
                if (p.isForMainFrame()) v.post(() -> { if (!ligando) mostrarLigar(Ligacao.existe(Tela.this) ? "longe" : "cortado"); });
            }
            @Override public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail d) {
                if (v == web) recreate();
                return true;
            }
        });
        web.loadUrl(base + (rota.isEmpty() ? "/?de=app" : rota));
    }

    private void atalho(String qual) {
        if ("avisos".equals(qual)) {
            abrir(new Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, getPackageName()));
        } else if ("trocar".equals(qual)) {
            new AlertDialog.Builder(this).setTitle(R.string.trocar_titulo).setMessage(R.string.trocar_texto)
                    .setPositiveButton(R.string.trocar_sim, (d, x) -> { esquecer(); mostrarLigar("inicio"); })
                    .setNegativeButton(R.string.cancelar, null).show();
        }
    }

    private void esquecer() {
        stopService(new Intent(this, Avisos.class));
        Tunel.fechar();
        Ligacao.esquecer(this);
        CookieManager.getInstance().removeAllCookies(null);
        WebStorage.getInstance().deleteAllData();
        getSystemService(NotificationManager.class).cancelAll();
    }

    private void abrir(Intent i) {
        try { startActivity(i); } catch (ActivityNotFoundException e) { /* nada neste celular abre isso */ }
    }

    // ---- ligar ----

    private static int vez;

    private void mostrarLigar(String estado) {
        ligando = true;
        procura = 0;
        if (estado.equals("longe")) procurar(procura = ++vez);
        nova();
        web.addJavascriptInterface(new Ponte(), "Ponte");
        web.setWebViewClient(new WebViewClient() {
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest p) { return true; }
        });
        web.loadUrl("file:///android_asset/ligar.html#" + estado);
    }

    /** Fora de alcance: segue tentando sozinho e abre o painel assim que der. */
    private void procurar(int minha) {
        Ligacao.FIOS.execute(() -> {
            while (procura == minha && !isDestroyed()) {
                try {
                    Ligacao.conversar(this, "TELA", "").close();
                    runOnUiThread(() -> { if (procura == minha && !isDestroyed()) mostrarPainel(pendente); });
                    return;
                } catch (Ligacao.Cortado e) {
                    if (Ligacao.cortouMesmo(this, e)) Tunel.aoCortar.run();
                    return;
                } catch (IOException e) {
                    contar("porque", porque(e));
                }
                try { Thread.sleep(4000); } catch (InterruptedException e) { return; }
            }
        });
    }

    private String porque(Throwable e) {
        return getSystemService(android.net.ConnectivityManager.class).getActiveNetwork() == null ? "semrede" : Ligacao.motivo(e);
    }

    private void contar(String funcao, String valor) {
        runOnUiThread(() -> { if (ligando && !isDestroyed()) web.evaluateJavascript(funcao + "(" + JSONObject.quote(valor) + ")", null); });
    }

    private void parear(Ligacao.Convite c) {
        if (c == null) {
            contar("deuErro", "codigo");
            return;
        }
        contar("mostrar", "ligando");
        pareando = true;
        Ligacao.FIOS.execute(() -> {
            try {
                String marca = Build.MANUFACTURER, modelo = Build.MODEL;
                String nome = modelo.toLowerCase().startsWith(marca.toLowerCase()) ? modelo : marca + " " + modelo;
                Ligacao.parear(this, c, nome.substring(0, 1).toUpperCase() + nome.substring(1));
                runOnUiThread(() -> {
                    pareando = false;
                    if (isDestroyed()) return;
                    mostrarPainel("");
                    Avisos.ligar(this);
                    if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED)
                        requestPermissions(new String[] {Manifest.permission.POST_NOTIFICATIONS}, 2);
                });
            } catch (Exception e) {
                android.util.Log.w("painel", "ligar", e);
                runOnUiThread(() -> pareando = false);
                contar("deuErro", porque(e));
            }
        });
    }

    /** O que a página de ligar pode pedir. A tela do painel não recebe isto. */
    private final class Ponte {
        @JavascriptInterface public void camera() {
            runOnUiThread(() -> startActivityForResult(new Intent(Tela.this, Camera.class), LER));
        }
        @JavascriptInterface public void colar() {
            runOnUiThread(() -> {
                ClipData d = getSystemService(ClipboardManager.class).getPrimaryClip();
                CharSequence t = d == null || d.getItemCount() == 0 ? "" : d.getItemAt(0).coerceToText(Tela.this);
                parear(Ligacao.lerConvite(t == null ? "" : t.toString()));
            });
        }
        @JavascriptInterface public void digitar(String endereco, String codigo) {
            Ligacao.Convite c = Ligacao.lerConvite(codigo);
            if (c == null) c = Ligacao.lerConvite(endereco); // colou o código inteiro no primeiro campo
            parear(c != null ? c : Ligacao.digitado(endereco, codigo));
        }
        @JavascriptInterface public void deNovo() { runOnUiThread(() -> mostrarPainel(pendente)); }
        @JavascriptInterface public void trocar() { runOnUiThread(() -> atalho("trocar")); }
    }

    @Override protected void onActivityResult(int pedido, int r, Intent i) {
        super.onActivityResult(pedido, r, i);
        if (pedido == LER && r == RESULT_OK && i != null) parear(Ligacao.lerConvite(i.getStringExtra("texto")));
        else if (pedido == LER && r == Camera.SEM_CAMERA) contar("deuErro", "camera");
    }
}

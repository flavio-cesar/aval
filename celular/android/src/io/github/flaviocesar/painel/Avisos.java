package io.github.flaviocesar.painel;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.net.ConnectivityManager;
import android.net.Network;
import android.os.Build;
import android.os.IBinder;
import java.io.IOException;
import java.io.InputStream;
import java.net.Socket;
import org.json.JSONException;
import org.json.JSONObject;

/** Fica ligado ao computador e mostra os avisos, sem passar por serviço nenhum. */
public final class Avisos extends Service {
    private static final String LIGACAO = "ligacao", PERGUNTAS = "perguntas";
    private static volatile Avisos atual;
    private volatile boolean vivo;
    private volatile Socket conversa;
    private volatile int estado = R.string.procurando;
    private final Object vez = new Object();
    private Thread fio;
    private ConnectivityManager.NetworkCallback rede;
    private Network agora;

    static void ligar(Context c) {
        if (!Ligacao.existe(c)) return;
        try {
            c.startForegroundService(new Intent(c, Avisos.class));
        } catch (RuntimeException e) {
            // O Android não deixou agora. A próxima vez que o aplicativo abrir resolve.
            android.util.Log.w("painel", "avisos", e);
        }
    }

    /** A tela alcançou o computador: não precisa esperar a próxima tentativa. */
    static void voltou() {
        Avisos a = atual;
        if (a != null && a.conversa == null) synchronized (a.vez) { a.vez.notifyAll(); }
    }

    @Override public IBinder onBind(Intent i) { return null; }

    @Override public void onCreate() {
        NotificationManager n = getSystemService(NotificationManager.class);
        NotificationChannel l = new NotificationChannel(LIGACAO, getString(R.string.canal_ligacao), NotificationManager.IMPORTANCE_MIN);
        l.setShowBadge(false);
        n.createNotificationChannel(l);
        n.createNotificationChannel(new NotificationChannel(PERGUNTAS, getString(R.string.canal_perguntas), NotificationManager.IMPORTANCE_HIGH));
    }

    @Override public int onStartCommand(Intent i, int f, int id) {
        Notification n = fixo(estado);
        if (Build.VERSION.SDK_INT >= 34) startForeground(1, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_REMOTE_MESSAGING);
        else startForeground(1, n);
        if (!Ligacao.existe(this)) {
            stopSelf();
            return START_NOT_STICKY;
        }
        if (fio == null) {
            vivo = true;
            atual = this;
            fio = new Thread(this::trabalhar, "avisos");
            fio.start();
            ConnectivityManager c = getSystemService(ConnectivityManager.class);
            // O Android conta a rede atual assim que alguém pergunta. Isso não é troca de
            // rede: tratar como se fosse derrubava a tela que estava acabando de abrir.
            agora = c.getActiveNetwork();
            rede = new ConnectivityManager.NetworkCallback() {
                @Override public void onAvailable(Network n) { trocou(n); }
                @Override public void onLost(Network n) { trocou(null); }
            };
            c.registerDefaultNetworkCallback(rede);
        }
        return START_STICKY;
    }

    private synchronized void trocou(Network nova) {
        if (nova != null && nova.equals(agora)) return;
        agora = nova;
        acordar();
    }

    /** Trocou de rede: a conversa antiga morreu mesmo que ainda não pareça. */
    private void acordar() {
        Ligacao.redeMudou();
        Tunel.soltar();
        Socket s = conversa;
        if (s != null) Ligacao.FIOS.execute(() -> { try { s.close(); } catch (IOException e) { /* já fechou */ } });
        synchronized (vez) { vez.notifyAll(); }
    }

    @Override public void onDestroy() {
        vivo = false;
        atual = null;
        if (rede != null) getSystemService(ConnectivityManager.class).unregisterNetworkCallback(rede);
        acordar();
    }

    private void trabalhar() {
        long espera = 3000;
        while (vivo) {
            try (Socket s = Ligacao.conversar(this, "AVISOS", " " + Ligacao.ultimoAviso(this))) {
                conversa = s;
                s.setSoTimeout(130_000); // o painel dá sinal a cada 50 segundos
                InputStream e = s.getInputStream();
                boolean primeiro = true;
                while (vivo) {
                    JSONObject r = new JSONObject(Ligacao.linha(e));
                    if (primeiro) fixar(R.string.ligado);
                    primeiro = false;
                    espera = 3000;
                    JSONObject a = r.optJSONObject("aviso");
                    if (a != null) mostrar(a);
                    // Num sinal sem aviso, volta um pouco no tempo: pode haver um a caminho.
                    Ligacao.guardarAviso(this, r.getLong("em") - (a == null ? 15_000 : 0));
                }
            } catch (Ligacao.Cortado e) {
                if (!vivo) return;
                if (!Ligacao.cortouMesmo(this, e)) continue; // foi ligado de novo no meio do caminho
                Ligacao.esquecer(this);
                Tunel.aoCortar.run();
                stopSelf();
                return;
            } catch (IOException | JSONException e) {
                // cai e tenta de novo, cada vez com mais calma
            } finally {
                conversa = null;
            }
            if (!vivo) return;
            fixar(R.string.procurando);
            synchronized (vez) {
                try { vez.wait(espera); } catch (InterruptedException e) { return; }
            }
            espera = Math.min(espera * 2, 120_000);
        }
    }

    private void mostrar(JSONObject a) {
        String marca = a.optString("tag", "esperando");
        // Com a tela aberta a pergunta já aparece ali.
        if (Tela.visivel && !marca.equals("teste")) return;
        Notification n = new Notification.Builder(this, PERGUNTAS)
                .setSmallIcon(R.drawable.selo).setColor(getColor(R.color.destaque))
                .setContentTitle(a.optString("titulo")).setContentText(a.optString("corpo"))
                .setStyle(new Notification.BigTextStyle().bigText(a.optString("corpo")))
                .setContentIntent(abrir(a.optString("url", "/"), 2)).setAutoCancel(true)
                .setCategory(Notification.CATEGORY_MESSAGE).build();
        getSystemService(NotificationManager.class).notify(marca, 2, n);
    }

    private PendingIntent abrir(String rota, int id) {
        Intent i = new Intent(this, Tela.class).putExtra("rota", rota).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        return PendingIntent.getActivity(this, id, i, PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
    }

    private Notification fixo(int texto) {
        return new Notification.Builder(this, LIGACAO).setSmallIcon(R.drawable.selo).setColor(getColor(R.color.destaque))
                .setContentTitle(getString(texto)).setContentIntent(abrir("", 1)).setOngoing(true).setShowWhen(false).build();
    }

    private void fixar(int texto) {
        if (estado == texto) return;
        estado = texto;
        if (vivo) getSystemService(NotificationManager.class).notify(1, fixo(texto));
    }
}

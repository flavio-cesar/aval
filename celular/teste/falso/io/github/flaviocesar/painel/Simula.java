package io.github.flaviocesar.painel;

import android.app.NotificationManager;
import android.content.Context;
import android.net.ConnectivityManager;
import android.net.Network;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;

/**
 * O código de rede do aplicativo, o de verdade, sem Android. Lê ordens na entrada
 * e responde uma linha para cada. O resto do aparelho é de mentira (falso/).
 */
public final class Simula {
    static Avisos avisos;
    static String selo = "", biscoito = "";

    public static void main(String[] a) throws Exception {
        Context c = new Context();
        PrintStream diz = new PrintStream(new FileOutputStream(FileDescriptor.out), true, "UTF-8");
        BufferedReader e = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8));
        Tunel.aoCortar = () -> Ligacao.esquecer(c);
        for (String l; (l = e.readLine()) != null;) {
            String[] p = l.split(" ", 4);
            long t = System.nanoTime();
            String r;
            try {
                switch (p[0]) {
                    case "parear": case "parear-rua": {
                        Ligacao.Convite x = Ligacao.lerConvite(p[1]);
                        if (p[0].equals("parear-rua")) x.lugares.removeIf(y -> !y.startsWith("ponte="));
                        Ligacao.parear(c, x, "Celular de teste");
                        r = "ligado";
                        break;
                    }
                    case "avisos": // o serviço nasce, como quando o aplicativo abre
                        avisos = new Avisos();
                        avisos.onCreate();
                        avisos.onStartCommand(null, 0, 1);
                        r = "ok";
                        break;
                    case "trocar-rede":
                        ConnectivityManager.rede = new Network();
                        ConnectivityManager.quem.onAvailable(ConnectivityManager.rede);
                        r = "ok";
                        break;
                    case "esquecer": // Trocar de computador
                        if (avisos != null) avisos.onDestroy();
                        Tunel.fechar();
                        Ligacao.esquecer(c);
                        r = "ok";
                        break;
                    case "caminho": r = c.getSharedPreferences("ligacao", 0).getString("ultimo", "").startsWith("ponte=") ? "ponte" : "casa"; break;
                    case "caminho-velho": c.getSharedPreferences("ligacao", 0).edit().putString("ultimo", "192.0.2.1").putString("lugares", "192.0.2.1," + c.getSharedPreferences("ligacao", 0).getString("lugares", "")).commit(); r = "ok"; break;
                    case "notificacoes": r = String.join(" | ", NotificationManager.AVISOS); break;
                    case "abrir": { // a tela abre e, no mesmo instante, o serviço de avisos nasce
                        Socket s = pedir(c, "GET", "/", null);
                        Avisos x = new Avisos();
                        x.onCreate();
                        x.onStartCommand(null, 0, 1);
                        avisos = x;
                        r = ler(s);
                        r = r.substring(0, Math.min(15, r.length())).trim();
                        break;
                    }
                    case "entrar": {
                        r = ler(pedir(c, "POST", "/api/entrar", p[1]));
                        java.util.regex.Matcher m = java.util.regex.Pattern.compile("\"selo\":\"([^\"]+)").matcher(r);
                        if (m.find()) selo = m.group(1);
                        m = java.util.regex.Pattern.compile("(?i)set-cookie: ([^;]+)").matcher(r);
                        if (m.find()) biscoito = m.group(1);
                        r = r.split("\r\n")[0];
                        break;
                    }
                    default: // GET rota | POST rota corpo
                        r = ler(pedir(c, p[0], p[1], p.length > 2 ? l.substring(p[0].length() + p[1].length() + 2) : null));
                        r = r.split("\r\n")[0] + " " + r.substring(r.indexOf("\r\n\r\n") + 4).replaceAll("[\r\n]+", " ");
                }
            } catch (Exception x) {
                r = "ERRO " + Ligacao.motivo(x) + " " + x;
            }
            diz.println((System.nanoTime() - t) / 1_000_000 + " ms " + r);
        }
        System.exit(0);
    }

    static Socket pedir(Context c, String metodo, String rota, String corpo) throws IOException {
        URI u = URI.create(Tunel.endereco(c));
        Socket s = new Socket(u.getHost(), u.getPort());
        s.setSoTimeout(40_000);
        byte[] b = corpo == null ? new byte[0] : corpo.getBytes(StandardCharsets.UTF_8);
        s.getOutputStream().write((metodo + " " + rota + " HTTP/1.1\r\nHost: 127.0.0.1:" + u.getPort() + "\r\nConnection: close\r\nOrigin: http://127.0.0.1:" + u.getPort()
                + "\r\nX-Painel-Selo: " + selo + "\r\nCookie: " + biscoito + (corpo == null ? "" : "\r\nContent-Type: application/json\r\nContent-Length: " + b.length) + "\r\n\r\n").getBytes(StandardCharsets.UTF_8));
        s.getOutputStream().write(b);
        s.getOutputStream().flush();
        return s;
    }

    static String ler(Socket s) throws IOException {
        String r = new String(s.getInputStream().readAllBytes(), StandardCharsets.UTF_8);
        if (r.isEmpty()) throw new IOException("a tela caiu no meio");
        return r;
    }
}

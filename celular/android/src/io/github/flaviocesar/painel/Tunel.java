package io.github.flaviocesar.painel;

import android.content.Context;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.util.Collections;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;

/**
 * Uma porta só deste aparelho que leva a tela até o computador, por dentro da
 * conexão cifrada. O endereço da tela fica sempre igual, em casa ou na rua, então
 * o acesso e o que já foi baixado continuam valendo.
 */
final class Tunel {
    private static ServerSocket porta;
    private static final Set<Socket> abertos = Collections.newSetFromMap(new ConcurrentHashMap<>());
    static volatile Runnable aoCortar = () -> {};

    /** Endereço da tela. Abre a porta na primeira vez. */
    static synchronized String endereco(Context ctx) throws IOException {
        if (porta == null) {
            Context app = ctx.getApplicationContext();
            InetAddress aqui = InetAddress.getByAddress(new byte[] {127, 0, 0, 1});
            int guardada = Ligacao.portaLocal(app);
            ServerSocket s = new ServerSocket();
            s.setReuseAddress(true);
            try {
                s.bind(new InetSocketAddress(aqui, guardada), 32);
            } catch (IOException e) { // outro programa pegou a porta: usa uma nova
                s.close();
                s = new ServerSocket(0, 32, aqui);
            }
            if (s.getLocalPort() != guardada) Ligacao.guardarPortaLocal(app, s.getLocalPort());
            porta = s;
            ServerSocket minha = s;
            Ligacao.FIOS.execute(() -> atender(app, minha));
        }
        return "http://127.0.0.1:" + porta.getLocalPort();
    }

    static synchronized void fechar() {
        if (porta != null) try { porta.close(); } catch (IOException e) { /* já fechou */ }
        porta = null;
        soltar();
    }

    /** Derruba as conversas presas numa rede que não existe mais. */
    static void soltar() {
        for (Socket s : abertos) fecha(s);
    }

    private static void atender(Context app, ServerSocket s) {
        while (!s.isClosed()) {
            try {
                Socket n = s.accept();
                Ligacao.FIOS.execute(() -> levar(app, n));
            } catch (IOException e) {
                if (s.isClosed()) return;
            }
        }
    }

    private static void levar(Context app, Socket perto) {
        Socket longe = null;
        abertos.add(perto);
        try {
            longe = Ligacao.conversar(app, "TELA", "");
            longe.setSoTimeout(150_000);
            Avisos.voltou();
            abertos.add(longe);
            Socket l = longe;
            Ligacao.FIOS.execute(() -> passar(perto, l));
            passar(l, perto);
        } catch (Ligacao.Cortado e) {
            if (Ligacao.cortouMesmo(app, e)) aoCortar.run();
        } catch (IOException e) {
            // fora de alcance: a tela mostra o que já tinha
        } finally {
            fecha(perto);
            fecha(longe);
        }
    }

    private static void passar(Socket de, Socket para) {
        byte[] b = new byte[16384];
        try {
            InputStream e = de.getInputStream();
            OutputStream s = para.getOutputStream();
            for (int n; (n = e.read(b)) >= 0;) {
                s.write(b, 0, n);
                s.flush();
            }
        } catch (IOException e) {
            // um dos lados foi embora
        } finally {
            fecha(de);
            fecha(para);
        }
    }

    private static void fecha(Socket s) {
        if (s == null) return;
        abertos.remove(s);
        // Fechar TLS escreve na rede; na tela principal o Android não deixa.
        Ligacao.FIOS.execute(() -> { try { s.close(); } catch (IOException e) { /* já fechou */ } });
    }
}

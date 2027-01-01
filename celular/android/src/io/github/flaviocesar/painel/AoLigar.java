package io.github.flaviocesar.painel;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;

/** Volta a escutar os avisos quando o celular liga ou o aplicativo é atualizado. */
public final class AoLigar extends BroadcastReceiver {
    @Override public void onReceive(Context c, Intent i) { Avisos.ligar(c); }
}

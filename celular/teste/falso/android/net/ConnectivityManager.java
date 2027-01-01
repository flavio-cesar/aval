package android.net;
/** Como o Android de verdade: quem se inscreve recebe a rede atual logo em seguida. */
public class ConnectivityManager {
    public static volatile Network rede = new Network();
    public static volatile NetworkCallback quem;
    public static class NetworkCallback {
        public void onAvailable(Network n) { }
        public void onLost(Network n) { }
    }
    public Network getActiveNetwork() { return rede; }
    public void registerDefaultNetworkCallback(NetworkCallback c) { quem = c; new Thread(() -> c.onAvailable(rede)).start(); }
    public void unregisterNetworkCallback(NetworkCallback c) { quem = null; }
}

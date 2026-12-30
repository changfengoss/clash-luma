package app.luma.client;

// Android classifies cost, including metered Wi-Fi. An unknown cost is never
// treated as free when the user has opted in to unmetered-only updates.
final class UpdatePolicy {
    static boolean allows(String path, boolean unmeteredOnly, boolean unmetered) {
        if ("offline".equals(path) || "portal".equals(path)) return false;
        return !unmeteredOnly || unmetered;
    }
}

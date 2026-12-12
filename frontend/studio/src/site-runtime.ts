export interface SiteSettings { site_name?: string; site_logo?: string; backend_mode_enabled?: boolean; menu_visibility?: Record<string, boolean>; menu_labels?: Record<string, string> }
declare global {
    interface Window {
        __APP_CONFIG__?: SiteSettings;
        __IKUN_NATIVE_STUDIO_USER__?: string;
        __IKUN_STUDIO_DASHBOARD__?: '/dashboard' | '/admin/dashboard';
    }
}
export const siteName = () => window.__APP_CONFIG__?.site_name?.trim() || "IKUN2api";
export const studioLabel = (locale = "zh-CN") => window.__APP_CONFIG__?.menu_labels?.["/image-studio"]?.trim() || (locale === "en-US" ? "Infinite Canvas" : "无限画布");
export const studioName = (locale?: string) => `${siteName()} · ${studioLabel(locale)}`;
export function siteLogo() {
    const raw = window.__APP_CONFIG__?.site_logo?.trim() || "/logo.svg";
    try {
        const url = new URL(raw, window.location.origin);
        if (url.protocol === "https:" || url.protocol === "http:" || /^data:image\//i.test(raw)) return raw;
    } catch { /* Use the bundled logo for invalid settings. */ }
    return "/logo.svg";
}

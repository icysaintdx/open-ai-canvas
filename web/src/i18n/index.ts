import i18next, { type Resource } from "i18next";
import { initReactI18next } from "react-i18next";

import { useLocaleStore } from "@/stores/use-locale-store";
import { DEFAULT_LOCALE, type AppLocale } from "./locales";

type Bundle = Record<string, unknown>;

const BUNDLE_LOADERS: Record<AppLocale, () => Promise<{ bundle: Bundle }>> = {
    "zh-CN": () => import("./bundles/zh-CN"),
    "en-US": () => import("./bundles/en-US"),
    "fr-FR": () => import("./bundles/fr-FR"),
    "de-DE": () => import("./bundles/de-DE"),
    "ja-JP": () => import("./bundles/ja-JP"),
    "ko-KR": () => import("./bundles/ko-KR"),
};

const initialLocale = useLocaleStore.getState().locale;
const resources: Resource = {};

/** 只加载当前语言；非中文再加载中文兜底，避免把六种语言全部塞进首屏。 */
async function loadLocaleBundle(locale: AppLocale): Promise<Bundle> {
    const module = await BUNDLE_LOADERS[locale]();
    return module.bundle;
}

const [initialBundle, fallbackBundle] = await Promise.all([
    loadLocaleBundle(initialLocale),
    initialLocale === DEFAULT_LOCALE ? Promise.resolve(null) : loadLocaleBundle(DEFAULT_LOCALE),
]);

resources[initialLocale] = { translation: initialBundle };
if (fallbackBundle) resources[DEFAULT_LOCALE] = { translation: fallbackBundle };

/**
 * 应用唯一的 i18next 实例。语言来自 useLocaleStore（本设备偏好，首次按浏览器语言），
 * 缺失的键回退到简体中文，保证未翻译的页面仍可用。
 */
export const i18n = i18next.createInstance();

await i18n.use(initReactI18next).init({
    resources,
    lng: initialLocale,
    fallbackLng: DEFAULT_LOCALE,
    initAsync: false,
    returnNull: false,
    interpolation: { escapeValue: false },
});

const loadedLocales = new Set<AppLocale>([initialLocale, ...(fallbackBundle ? [DEFAULT_LOCALE] : [])]);

async function ensureLocale(locale: AppLocale) {
    if (loadedLocales.has(locale)) return;
    const bundle = await loadLocaleBundle(locale);
    i18n.addResourceBundle(locale, "translation", bundle, true, true);
    loadedLocales.add(locale);
}

useLocaleStore.subscribe((state, previous) => {
    if (state.locale !== previous.locale) {
        void ensureLocale(state.locale).then(() => i18n.changeLanguage(state.locale));
    }
});

/** 当前界面语言；用于 Intl 日期与数字格式化。 */
export function currentLocale(): AppLocale {
    return useLocaleStore.getState().locale;
}

/** 非组件代码（服务层、工具函数）使用的翻译函数。 */
export function translate(key: string, options?: Record<string, unknown>): string {
    return i18n.t(key, options) as string;
}

/**
 * 用户切换界面语言：保存偏好后整页刷新。部分文案在模块加载或缓存数据里生成，
 * 只靠组件重渲染会出现新旧语言混排；刷新保证整页使用同一种语言。
 */
export function switchLocale(next: AppLocale) {
    if (next === currentLocale()) return;
    useLocaleStore.getState().setLocale(next);
    if (typeof window !== "undefined") window.location.reload();
}

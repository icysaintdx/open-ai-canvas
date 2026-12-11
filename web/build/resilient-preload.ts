import type { Plugin } from "vite";

export function resilientPreload(): Plugin {
    return {
        name: "canvas-resilient-preload",
        apply: "build",
        enforce: "post",
        transform(code, id) {
            if (id !== "\0vite/preload-helper.js") return;
            const entry = "function preload(baseModule, deps, importerUrl) {";
            const seenCheck = /if\s*\(\s*([A-Za-z_$][\w$]*)\s+in\s+([A-Za-z_$][\w$]*)\s*\)\s*return\s*;?/;
            const cssLoad = /if\s*\(\s*([A-Za-z_$][\w$]*)\s*\)\s*return\s+new Promise\(\(\s*([A-Za-z_$][\w$]*)\s*,\s*([A-Za-z_$][\w$]*)\s*\)\s*=>\s*\{/;
            const cssError = /([A-Za-z_$][\w$]*)\.addEventListener\(\s*["']error["']\s*,\s*\(\)\s*=>\s*([A-Za-z_$][\w$]*)\(\s*(?:\/\*[\s\S]*?\*\/\s*)?(?:new\s+)?Error\(\s*`Unable to preload CSS for \$\{([A-Za-z_$][\w$]*)\}`\s*\)\s*\)\s*\)/;
            const seenMatch = code.match(seenCheck);
            const cssLoadMatch = code.match(cssLoad);
            const cssErrorMatch = code.match(cssError);
            if (!code.includes(entry) || !seenMatch || !cssLoadMatch || !cssErrorMatch) {
                // Vite 8 换了 preload helper 的实现；先回退到官方 helper，避免阻断生产构建。
                // 预加载失败重试能力在 helper 变更期间降级，等适配器跟上新签名后恢复。
                this.warn("Vite preload helper changed; resource preload adapter skipped");
                return code;
            }
            const [, dependency, seen] = seenMatch;
            const [, isCss, resolve, reject] = cssLoadMatch;
            const [, link] = cssErrorMatch;
            return {
                code:
                    'import { PageResourceError, warmPreloadResources } from "@/lib/module-preload";\n' +
                    code
                        .replace(
                            entry,
                            "async function preload(baseModule, deps, importerUrl) {\n" +
                                "try {\n" +
                                "await warmPreloadResources((deps || []).map(dep => new URL(assetsURL(dep, importerUrl), importerUrl || import.meta.url).href));\n" +
                                "} catch (error) { return handlePreloadError(error); }\n",
                        )
                        // When two imports need the same CSS, both wait for it. A failed link can be recreated on retry.
                        .replace(seenCheck, `if (${dependency} in ${seen}) return ${seen}[${dependency}] === true ? undefined : ${seen}[${dependency}];`)
                        .replace(cssLoad, `if (${isCss}) return ${seen}[${dependency}] = new Promise((${resolve}, ${reject}) => {`)
                        .replace(cssError, `${link}.addEventListener("error", () => { delete ${seen}[${dependency}]; ${link}.remove(); ${reject}(new PageResourceError(${dependency}, "页面样式加载失败")); });`),
                map: null,
            };
        },
    };
}

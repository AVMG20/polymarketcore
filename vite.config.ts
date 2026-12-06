import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, resolve } from 'node:path';
import inertia from '@inertiajs/vite';
import tailwindcss from '@tailwindcss/vite';
import vue from '@vitejs/plugin-vue';
import laravel from 'laravel-vite-plugin';
import AutoImport from 'unplugin-auto-import/vite';
import Components from 'unplugin-vue-components/vite';
import { defineConfig, lazyPlugins, type Plugin } from 'vite-plus';

export default defineConfig({
    lint: {
        ignorePatterns: ['public/**', 'bootstrap/ssr/**', 'storage/**', 'resources/js/*.d.ts', 'resources/js/components/ui/**'],
        options: { denyWarnings: false, typeAware: false, typeCheck: false },
    },
    fmt: {
        printWidth: 160,
        tabWidth: 4,
        semi: false,
        singleQuote: true,
        ignorePatterns: ['**/*.md', 'resources/views/**', 'resources/js/components/ui/**'],
    },
    resolve: {
        alias: {
            '@': resolve(import.meta.dirname, 'resources/js'),
            '#shared': resolve(import.meta.dirname, 'resources/js/shared'),
        },
    },
    plugins: lazyPlugins(() => [
        laravel({
            input: ['resources/css/app.css', 'resources/js/app.ts'],
            refresh: false,
            detectTls: false,
        }),
        inertia(),
        vue({ template: { transformAssetUrls: { base: null, includeAbsolute: false } } }),
        tailwindcss(),
        // Composables, utils and Vue's API without imports, as the Nuxt hub had them.
        AutoImport({
            imports: ['vue', { '@inertiajs/vue3': ['router', 'usePage', 'usePoll'] }],
            dirs: ['resources/js/composables', 'resources/js/utils'],
            dts: 'resources/js/auto-imports.d.ts',
            vueTemplate: true,
        }),
        // pnx/GemChip.vue is <PnxGemChip>, home/Dashboard.vue <HomeDashboard>; ui components are imported.
        Components({
            dirs: [],
            dts: 'resources/js/components.d.ts',
            resolvers: [(name) => resolvePrefixed(name)],
        }),
        precompress(),
    ]),
    build: {
        chunkSizeWarningLimit: 1200,
    },
    server: {
        host: 'localhost',
        watch: { ignored: ['**/storage/**'] },
    },
});

/** <PnxGemChip> → components/pnx/GemChip.vue, <HomeLanding> → components/home/Landing.vue. */
function resolvePrefixed(name: string) {
    for (const [prefix, dir] of [['Pnx', 'pnx'], ['Home', 'home']] as const) {
        if (!name.startsWith(prefix)) continue;
        const file = resolve(import.meta.dirname, 'resources/js/components', dir, `${name.slice(prefix.length)}.vue`);
        try {
            if (statSync(file).isFile()) return { name: 'default', from: file };
        } catch {
            // not one of ours
        }
    }

    return undefined;
}

/** Writes .br and .gz copies of the built JS and CSS, which the server sends to browsers that accept them. */
function precompress(): Plugin {
    return {
        name: 'precompress',
        apply: 'build',
        async closeBundle() {
            const { brotliCompressSync, gzipSync, constants } = await import('node:zlib');
            const { writeFileSync } = await import('node:fs');
            const dir = join('public', 'build', 'assets');
            for (const file of files(dir, /\.(js|css|svg)$/)) {
                const data = readFileSync(file);
                if (data.length < 1024) continue;
                writeFileSync(file + '.gz', gzipSync(data, { level: 9 }));
                writeFileSync(file + '.br', brotliCompressSync(data, { params: { [constants.BROTLI_PARAM_QUALITY]: 11 } }));
            }
        },
    };
}

function files(dir: string, ext: RegExp): string[] {
    return readdirSync(dir).flatMap((name) => {
        const path = join(dir, name);
        return statSync(path).isDirectory() ? files(path, ext) : ext.test(name) ? [path] : [];
    });
}

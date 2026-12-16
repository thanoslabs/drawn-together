import { defineConfig } from 'vite';

const environment=(globalThis as {process?:{env?:Record<string,string|undefined>}}).process?.env;

export default defineConfig({
  base: environment?.VITE_BASE_PATH ?? '/',
});

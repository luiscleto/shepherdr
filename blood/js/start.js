// Starts the page in its element.
import { fail, startPage } from "./page.js";
const root = document.querySelector("#app");
startPage(fetch("/page.wasm"), root).catch((error) => fail(root, error));

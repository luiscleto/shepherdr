// Starts the page in its element.
import { fail, startPage } from "./page.js";
const root = document.querySelector("#app");
startPage(fetch(new URL("./page.wasm", import.meta.url)), root).catch((error) => fail(root, error));

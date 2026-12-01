/* @refresh reload */
import { render } from "solid-js/web";
import "./styles.css";
import "./app.css";
import "./app.css";
import App from "./App";
import "./error";

const root = document.getElementById("root");
if (!root) throw new Error("#root: punctul de montare lipsește din index.html");

render(() => <App />, root);

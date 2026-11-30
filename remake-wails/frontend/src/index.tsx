/* @refresh reload */
import { render } from "solid-js/web";
import "./styles.css";
import App from "./App";

const root = document.getElementById("root");
if (!root) throw new Error("#root mount point missing from index.html");

render(() => <App />, root);

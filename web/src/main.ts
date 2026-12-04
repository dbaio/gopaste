import { mount, type Component } from 'svelte';
import './app.css';
import App from './App.svelte';
import Cli from './Cli.svelte';
import Security from './Security.svelte';
import View from './View.svelte';

const pages: Record<string, Component> = { '/security': Security, '/cli': Cli };
const page: Component = location.pathname.startsWith('/s/') ? View : (pages[location.pathname] ?? App);

export default mount(page, { target: document.getElementById('app')! });

'use strict';
// Logos of well-known apps. The drawings are in logos/logos.svg, one <symbol> each.

const LOGOS = {'.NET': 'dotnet', 'Android Studio': 'androidstudio', Antigravity: 'antigravity', CUDA: 'nvidia', ChatGPT: 'openai', Whisper: 'openai', Chocolatey: 'chocolatey', 'Claude Code': 'claudecode', 'Claude desktop': 'claude', Cline: 'cline', Codex: 'codex', ComfyUI: 'comfyui', Cursor: 'cursor', DBeaver: 'dbeaver', Docker: 'docker', Figma: 'figma', Flutter: 'flutter', 'Gemini CLI': 'geminicli', Git: 'git', 'GitHub Copilot': 'githubcopilot', 'GitHub Desktop': 'github', Go: 'go', Goose: 'goose', Homebrew: 'homebrew', 'Hugging Face': 'huggingface', Insomnia: 'insomnia', Java: 'java', 'JetBrains IDEs': 'jetbrains', Keras: 'keras', 'Keras datasets': 'keras', Kiro: 'kiro', 'LM Studio': 'lmstudio', MongoDB: 'mongodb', MySQL: 'mysql', 'Node.js': 'nodejs', Ollama: 'ollama', OpenClaw: 'openclaw', OpenCode: 'opencode', 'Playwright browsers': 'playwright', PostgreSQL: 'postgresql', Postman: 'postman', Python: 'python', 'PyTorch Hub': 'pytorch', 'Qwen Code': 'qwen', Rust: 'rust', 'scikit-learn': 'scikitlearn', Trae: 'trae', Unity: 'unity', 'Unreal Engine': 'unrealengine', 'VS Code': 'vscode', VirtualBox: 'virtualbox', 'Visual Studio': 'visualstudio', WSL: 'linux', Windsurf: 'windsurf', 'Xcode and Swift': 'swift', Zed: 'zed'};
// Docker images, by the last part of their name: "pgvector/pgvector:pg16" is pgvector.
const IMAGES = {postgres: 'postgresql', postgresql: 'postgresql', pgvector: 'postgresql', postgis: 'postgresql', mysql: 'mysql', mariadb: 'mariadb', mongo: 'mongodb', mongodb: 'mongodb', redis: 'redis', nginx: 'nginx', rabbitmq: 'rabbitmq', elasticsearch: 'elasticsearch', grafana: 'grafana', neo4j: 'neo4j', n8n: 'n8n', wordpress: 'wordpress', php: 'php', node: 'nodejs', python: 'python', golang: 'go', rust: 'rust', openjdk: 'java', ubuntu: 'ubuntu', debian: 'debian', ollama: 'ollama', playwright: 'playwright', pytorch: 'pytorch', cuda: 'nvidia', miniconda3: 'anaconda', anaconda3: 'anaconda'};
const imageLogo = name => { const k = (name || '').split('@')[0].split('/').at(-1).split(':')[0].toLowerCase(); return Object.hasOwn(IMAGES, k) ? IMAGES[k] : ''; };
const appLogo = name => Object.hasOwn(LOGOS, name || '') ? LOGOS[name] : '';

let drawn = new Set(); // the logos that are ready to use
async function readLogos() {
  const sheet = new DOMParser().parseFromString(await (await fetch('/logos/logos.svg')).text(), 'image/svg+xml').documentElement;
  sheet.id = 'logos'; sheet.setAttribute('aria-hidden', 'true');
  document.body.append(document.importNode(sheet, true));
  drawn = new Set([...document.querySelectorAll('#logos symbol')].map(s => s.id.slice(5)));
}
// A logo on a white disc, so that each one is clear on every colour.
function logo(name, size) {
  if (!drawn.has(name)) return null;
  const el = h('span.logo', {}, svg('svg', {'aria-hidden': 'true'}, svg('use', {href: '#logo-' + name})));
  if (size) el.style.width = el.style.height = size + 'px';
  return el;
}

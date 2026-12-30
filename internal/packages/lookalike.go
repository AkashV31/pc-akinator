package packages

import (
	"slices"
	"strings"
)

// Names that harmful packages like to imitate.
var popular = map[string][]string{
	Python: strings.Fields(`requests urllib3 numpy pandas scipy matplotlib scikit-learn tensorflow torch torchvision torchaudio transformers
		tokenizers datasets diffusers accelerate huggingface-hub safetensors langchain langchain-core langgraph llama-index openai anthropic
		google-generativeai google-genai mistralai cohere litellm ollama chromadb pinecone faiss-cpu sentence-transformers tiktoken pydantic
		fastapi uvicorn starlette flask django jinja2 werkzeug click typer rich httpx aiohttp boto3 botocore cryptography pyyaml python-dotenv
		python-dateutil pillow opencv-python selenium playwright beautifulsoup4 lxml scrapy sqlalchemy psycopg2 psycopg2-binary pymongo redis
		celery pytest setuptools wheel pip virtualenv poetry black ruff mypy jupyter notebook ipython streamlit gradio plotly seaborn keras
		xgboost lightgbm nltk spacy colorama tqdm certifi idna charset-normalizer attrs packaging protobuf grpcio paramiko discord-py
		python-telegram-bot web3 pyinstaller pywin32 pyautogui psutil websockets loguru tenacity crewai autogen mcp instructor`),
	Npm: strings.Fields(`react react-dom next vue nuxt svelte angular express fastify koa axios lodash underscore moment dayjs date-fns
		typescript eslint prettier webpack vite rollup esbuild babel-core jest vitest mocha chai cypress playwright puppeteer chalk commander
		yargs inquirer dotenv cors body-parser cookie-parser jsonwebtoken bcrypt bcryptjs mongoose mongodb mysql mysql2 redis ioredis prisma
		sequelize typeorm drizzle-orm zod joi uuid nanoid classnames clsx tailwindcss postcss autoprefixer sass styled-components
		framer-motion three socket.io socket.io-client ws graphql apollo-server openai langchain ollama ai electron electron-builder nodemon
		cross-env rimraf glob semver debug async request node-fetch cheerio sharp multer nodemailer stripe firebase discord.js web3 ethers
		zustand redux react-redux react-router react-router-dom swr react-query react-hook-form lucide-react concurrently husky lint-staged ts-node tsx`),
}

// lookalike names the popular package that a name differs from by one letter,
// by swapped letters or by its separators.
func lookalike(kind, name string) string {
	name = canon(name)
	list := popular[kind]
	if slices.ContainsFunc(list, func(p string) bool { return canon(p) == name }) {
		return ""
	}
	for _, p := range list {
		c := canon(p)
		if len(c) > 3 && (near(name, c) || strings.ReplaceAll(name, "-", "") == strings.ReplaceAll(c, "-", "")) || name == "python-"+c || name == "py"+c || name == c+"-js" || name == c+"js" || name == "node-"+c {
			return p
		}
	}
	return ""
}

// near reports whether one change of a letter turns a into b.
func near(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) < len(b) {
		return a[i:] == b[i+1:]
	}
	if i == len(a) {
		return false
	}
	return a[i+1:] == b[i+1:] || i+1 < len(a) && a[i] == b[i+1] && a[i+1] == b[i] && a[i+2:] == b[i+2:]
}

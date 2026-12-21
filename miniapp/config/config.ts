type Env = 'dev' | 'prod'

interface EnvConfig {
  baseUrl: string
}

const configs: Record<Env, EnvConfig> = {
  dev: {
    baseUrl: 'http://localhost:8080',
  },
  prod: {
    // Replace with your own HTTPS API domain before building for production
    baseUrl: 'https://api.example.com',
  },
}

const env: Env = 'dev'

export const config = configs[env]

export const repository = 'https://github.com/ArthurTab/boxray'
export const script = `${import.meta.env.SITE}${import.meta.env.BASE_URL.replace(/\/$/, '')}/install.sh`
export const installCommand = `curl -fsSL ${script} | sh`

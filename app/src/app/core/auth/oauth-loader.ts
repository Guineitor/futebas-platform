export interface GoogleIdApi {
  initialize(config: {
    client_id: string;
    callback: (response: { credential: string }) => void;
  }): void;
  renderButton(
    parent: HTMLElement,
    options: { theme?: string; size?: string; width?: number }
  ): void;
}

export interface AppleAuthApi {
  init(config: {
    clientId: string;
    scope: string;
    redirectURI: string;
    usePopup: boolean;
  }): void;
  signIn(): Promise<{
    auth: { id_token: string };
    user?: {
      name?: {
        givenName?: string;
        familyName?: string;
        firstName?: string;
        lastName?: string;
      };
    };
  }>;
}

interface OAuthWindow extends Window {
  google?: { accounts?: { id?: GoogleIdApi } };
  AppleID?: { auth?: AppleAuthApi };
}

const GOOGLE_SCRIPT_URL = 'https://accounts.google.com/gsi/client';
const APPLE_SCRIPT_URL =
  'https://appleid.cdn-apple.com/appleauth/static/jsapi/appleid/1/en_US/appleid.auth.js';

const scriptPromises = new Map<string, Promise<void>>();

function loadScript(src: string): Promise<void> {
  const cached = scriptPromises.get(src);
  if (cached) return cached;

  const promise = new Promise<void>((resolve, reject) => {
    const existing = document.querySelector<HTMLScriptElement>(`script[src="${src}"]`);
    const script = existing ?? document.createElement('script');
    script.src = src;
    script.async = true;
    script.defer = true;

    script.addEventListener('load', () => resolve(), { once: true });
    script.addEventListener('error', () => {
      scriptPromises.delete(src);
      reject(new Error(`Falha ao carregar script externo: ${src}`));
    }, { once: true });

    if (!existing) {
      document.head.appendChild(script);
    } else if (script.dataset['loaded'] === 'true') {
      resolve();
    }
  });

  scriptPromises.set(src, promise);
  return promise;
}

export function loadGoogleIdentity(): Promise<GoogleIdApi> {
  const win = window as OAuthWindow;
  const existing = win.google?.accounts?.id;
  if (existing) return Promise.resolve(existing);

  return loadScript(GOOGLE_SCRIPT_URL).then(() => {
    const api = (window as OAuthWindow).google?.accounts?.id;
    if (!api) throw new Error('Google Identity Services indisponível após carregar o script.');
    return api;
  });
}

export function loadAppleAuth(): Promise<AppleAuthApi> {
  const win = window as OAuthWindow;
  const existing = win.AppleID?.auth;
  if (existing) return Promise.resolve(existing);

  return loadScript(APPLE_SCRIPT_URL).then(() => {
    const api = (window as OAuthWindow).AppleID?.auth;
    if (!api) throw new Error('Apple Sign-In indisponível após carregar o script.');
    return api;
  });
}

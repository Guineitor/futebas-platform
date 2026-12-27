import { InjectionToken } from '@angular/core';

export interface AuthConfig {
  googleClientId: string;
  appleClientId: string;
  appleRedirectUri: string;
}

export const AUTH_CONFIG = new InjectionToken<AuthConfig>('AUTH_CONFIG', {
  factory: () => ({
    googleClientId: '414460050514-giogdhba49p5f2h5l73r1eo4ih26boo7.apps.googleusercontent.com',
    appleClientId: '',
    appleRedirectUri: window.location.origin
  })
});

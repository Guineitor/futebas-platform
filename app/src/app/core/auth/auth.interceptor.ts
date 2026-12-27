import { HttpContextToken, HttpErrorResponse, HttpInterceptorFn, HttpRequest } from '@angular/common/http';
import { inject } from '@angular/core';
import { catchError, from, switchMap, throwError } from 'rxjs';
import { AuthService } from './auth.service';

export const RETRIED = new HttpContextToken<boolean>(() => false);

const PUBLIC_AUTH_ROUTES = [
  '/auth/google',
  '/auth/apple',
  '/auth/email/register',
  '/auth/email/login',
  '/auth/refresh'
];

export const authInterceptor: HttpInterceptorFn = (req, next) => {
  const auth = inject(AuthService);
  const path = req.url.split('?')[0];
  const isProtectedAuthRoute = path.startsWith('/auth/') && !PUBLIC_AUTH_ROUTES.includes(path);

  const withBearer = (request: HttpRequest<unknown>, token: string | null): HttpRequest<unknown> =>
    token ? request.clone({ setHeaders: { Authorization: `Bearer ${token}` } }) : request;

  const outgoing = isProtectedAuthRoute ? withBearer(req, auth.getAccessToken()) : req;

  return next(outgoing).pipe(
    catchError((err: unknown) => {
      if (
        isProtectedAuthRoute &&
        err instanceof HttpErrorResponse &&
        err.status === 401 &&
        !req.context.get(RETRIED)
      ) {
        return from(auth.refresh()).pipe(
          switchMap((token) =>
            next(
              req.clone({
                context: req.context.set(RETRIED, true),
                setHeaders: { Authorization: `Bearer ${token}` }
              })
            )
          )
        );
      }
      return throwError(() => err);
    })
  );
};

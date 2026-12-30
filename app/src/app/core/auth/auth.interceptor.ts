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
  const path = req.url.split('?')[0];
  const isProtected =
    path.startsWith('/api/') ||
    (path.startsWith('/auth/') && !PUBLIC_AUTH_ROUTES.includes(path));

  if (!isProtected) {
    return next(req);
  }

  const auth = inject(AuthService);
  const withBearer = (request: HttpRequest<unknown>, token: string | null): HttpRequest<unknown> =>
    token ? request.clone({ setHeaders: { Authorization: `Bearer ${token}` } }) : request;

  const outgoing = withBearer(req, auth.getAccessToken());

  return next(outgoing).pipe(
    catchError((err: unknown) => {
      if (
        err instanceof HttpErrorResponse &&
        err.status === 401 &&
        !req.context.get(RETRIED)
      ) {
        return from(auth.refresh()).pipe(
          catchError((refreshErr: unknown) => {
            auth.expireSession();
            return throwError(() => refreshErr);
          }),
          switchMap((token) =>
            next(
              req.clone({
                context: req.context.set(RETRIED, true),
                setHeaders: { Authorization: `Bearer ${token}` }
              })
            ).pipe(
              catchError((retryErr: unknown) => {
                if (retryErr instanceof HttpErrorResponse && retryErr.status === 401) {
                  auth.expireSession();
                }
                return throwError(() => retryErr);
              })
            )
          )
        );
      }
      return throwError(() => err);
    })
  );
};

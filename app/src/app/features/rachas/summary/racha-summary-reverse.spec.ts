import { provideZonelessChangeDetection } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { HttpErrorResponse, provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AuthService } from '../../../core/auth/auth.service';
import { RachaSummaryApiService } from './racha-summary-api.service';
import { ReverseMonthlyFeeResponse } from './summary.model';

describe('RachaSummaryApiService — estorno de mensalidade (FUT-49)', () => {
  let httpMock: HttpTestingController;
  let service: RachaSummaryApiService;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: AuthService, useValue: { getAccessToken: () => 'jwt-token' } }
      ]
    });
    httpMock = TestBed.inject(HttpTestingController);
    service = TestBed.inject(RachaSummaryApiService);
  });

  afterEach(() => {
    httpMock.verify();
  });

  it('reverseMonthlyFee com mês envia POST em /reverse com body { month }, headers e resposta tipada', () => {
    const expected: ReverseMonthlyFeeResponse = {
      userId: 'user-1',
      externalId: null,
      isExternal: false,
      month: '2027-02',
      amountCents: 15000,
      status: 'PENDING',
      paidAt: null
    };
    let received: ReverseMonthlyFeeResponse | undefined;

    service.reverseMonthlyFee('team-1', 'user-1', '2027-02').subscribe((res) => {
      received = res;
    });

    const req = httpMock.expectOne('/api/teams/team-1/monthly-fees/user-1/reverse');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({ month: '2027-02' });
    expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    req.flush(expected);
    expect(received).toEqual(expected);
  });

  it('reverseMonthlyFee sem mês envia body {}', () => {
    service.reverseMonthlyFee('team-1', 'user-1').subscribe();

    const req = httpMock.expectOne('/api/teams/team-1/monthly-fees/user-1/reverse');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({});
    expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    req.flush({
      userId: 'user-1',
      externalId: null,
      isExternal: false,
      month: '2027-03',
      amountCents: 15000,
      status: 'PENDING',
      paidAt: null
    });
  });

  it('reverseExternalMonthlyFee com mês envia POST em externals/{id}/reverse e mapeia resposta', () => {
    const expected: ReverseMonthlyFeeResponse = {
      userId: null,
      externalId: 'ext-1',
      isExternal: true,
      month: '2027-02',
      amountCents: 15000,
      status: 'PENDING',
      paidAt: null
    };
    let received: ReverseMonthlyFeeResponse | undefined;

    service.reverseExternalMonthlyFee('team-1', 'ext-1', '2027-02').subscribe((res) => {
      received = res;
    });

    const req = httpMock.expectOne('/api/teams/team-1/monthly-fees/externals/ext-1/reverse');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({ month: '2027-02' });
    expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    req.flush(expected);
    expect(received).toEqual(expected);
  });

  it('reverseExternalMonthlyFee sem mês envia body {}', () => {
    service.reverseExternalMonthlyFee('team-1', 'ext-1').subscribe();

    const req = httpMock.expectOne('/api/teams/team-1/monthly-fees/externals/ext-1/reverse');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({});
    expect(req.request.headers.get('Authorization')).toBe('Bearer jwt-token');
    req.flush({
      userId: null,
      externalId: 'ext-1',
      isExternal: true,
      month: '2027-03',
      amountCents: 15000,
      status: 'PENDING',
      paidAt: null
    });
  });

  it('erro 409 (MONTHLY_FEE_NOT_PAID) chega ao callback error como HttpErrorResponse', () => {
    let error: unknown;
    service.reverseMonthlyFee('team-1', 'user-1', '2027-02').subscribe({
      error: (err: unknown) => {
        error = err;
      }
    });

    const req = httpMock.expectOne('/api/teams/team-1/monthly-fees/user-1/reverse');
    req.flush(
      { error: { code: 'MONTHLY_FEE_NOT_PAID', message: 'Mensalidade não está paga.' } },
      { status: 409, statusText: 'Conflict' }
    );

    expect(error).toBeInstanceOf(HttpErrorResponse);
    expect((error as HttpErrorResponse).status).toBe(409);
  });
});

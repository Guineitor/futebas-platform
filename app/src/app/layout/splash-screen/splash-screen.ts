import { Component, computed, inject, input, output, signal } from '@angular/core';



@Component({
  selector: 'app-splash-screen',
  imports: [
    
  ],
  templateUrl: './splash-screen.html',
})
export class SplashScreen {

  readonly leaving = input(false);
  readonly dismissed = output<void>();
}

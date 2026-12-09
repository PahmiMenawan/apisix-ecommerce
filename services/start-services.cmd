@echo off
rem Membuka 4 jendela, satu per backend. Tutup jendelanya untuk mematikan.
cd /d "%~dp0"
start "auth-php :8011" cmd /k php -S 0.0.0.0:8011 -t auth
start "product-php :8012" cmd /k php -S 0.0.0.0:8012 -t product-php
start "product-go :8013" cmd /k go run ./product-go
start "checkout-go :8014" cmd /k go run ./checkout

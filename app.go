package main

import (
	"context"
	"fmt"
)

type App struct {
	ctx context.Context
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// Fungsi ini WAJIB ada di app.go agar bisa dipanggil oleh React/TypeScript
func (a *App) CekGejala(nama string, umur string, gender string, whatsapp string, pupilPutih bool) string {
	if pupilPutih {
		return fmt.Sprintf("⚠️ PERINGATAN RISIKO TINGGI\n\nHalo Orang Tua dari %s (%s, %s),\n\nAnak Anda menunjukkan gejala awal Leukokoria (refleks pupil putih).\nMohon segera periksakan ke Dokter Spesialis Mata terdekat!\n\nNomor WA Anda (%s) telah disimpan untuk koordinasi.", nama, gender, umur, whatsapp)
	}
	return fmt.Sprintf("✅ RISIKO RENDAH\n\nHalo %s, hasil skrining awal tidak menunjukkan gejala mutlak Leukokoria/Retinoblastoma. Tetap lakukan pemeriksaan berkala ya!", nama)
}

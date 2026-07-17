import { useState } from 'react';
import './App.css';
import { CekGejala } from "../wailsjs/go/main/App";

function App() {
  const [mulaiGame, setMulaiGame] = useState<boolean>(false);

  const [nama, setNama] = useState<string>('');
  const [umur, setUmur] = useState<string>('');
  const [gender, setGender] = useState<string>('Laki-laki');
  const [whatsapp, setWhatsapp] = useState<string>('');
  const [pupilPutih, setPupilPutih] = useState<boolean>(false);
  const [hasil, setHasil] = useState<string>('');

  const handleSkrining = () => {
    CekGejala(nama, umur, gender, whatsapp, pupilPutih).then((res: string) => {
      setHasil(res);
    });
  };

  return (
    <div className="game-container">
      {/* TAMPILAN WELCOME SCREEN YANG PERSIS SAMA DENGAN POSTER */}
      {!mulaiGame ? (
        <div className="welcome-screen">
          {/* Ikon Hati Pink Retro */}
          <div className="pixel-heart">💖</div>
          
          <h1 className="welcome-title">PIXIE EYE</h1>
          
          {/* Slogan persis dari poster Anda */}
          <p className="welcome-slogan">
            A FLASH OF HOPE,<br/>A LIFETIME OF SIGHT
          </p>
          
          <button className="press-start-btn" onClick={() => setMulaiGame(true)}>
            PRESS START
          </button>
        </div>
      ) : (
        /* HALAMAN FORMULIR */
        <div>
          <h2 className="game-title">PIXIE EYE SCREENING</h2>
          
          <label className="game-label">NAMA ANAK (HERO):</label>
          <input 
            type="text" 
            className="game-input"
            value={nama} 
            onChange={(e) => setNama(e.target.value)} 
            placeholder="Nama Lengkap"
          />

          <label className="game-label">UMUR ANAK:</label>
          <input 
            type="text" 
            className="game-input"
            value={umur} 
            onChange={(e) => setUmur(e.target.value)} 
            placeholder="Contoh: 18 Bulan"
          />

          <label className="game-label">JENIS KELAMIN:</label>
          <select 
            className="game-select"
            value={gender} 
            onChange={(e) => setGender(e.target.value)}
          >
            <option value="Laki-laki">Laki-laki</option>
            <option value="Perempuan">Perempuan</option>
          </select>

          <label className="game-label">WHATSAPP ORANG TUA:</label>
          <input 
            type="text" 
            className="game-input"
            value={whatsapp} 
            onChange={(e) => setWhatsapp(e.target.value)} 
            placeholder="Contoh: 0812345678"
          />

          <div className="game-checkbox-container" onClick={() => setPupilPutih(!pupilPutih)}>
            <input 
              type="checkbox" 
              className="game-checkbox"
              id="pupil" 
              checked={pupilPutih} 
              onChange={(e) => setPupilPutih(e.target.checked)} 
              onClick={(e) => e.stopPropagation()} 
            />
            <label htmlFor="pupil" className="game-checkbox-label">
              PUPIL MATA BERWARNA PUTIH SAAT DIFOTO FLASH?
            </label>
          </div>

          <button className="game-button" onClick={handleSkrining}>
            RUN TEST
          </button>

          {hasil && (
            <div className={`result-box ${pupilPutih ? 'result-high' : 'result-low'}`}>
              {hasil}
            </div>
          )}
        </div>
      )}
    </div>
  );
}

export default App;
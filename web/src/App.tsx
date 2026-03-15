import { BrowserRouter, Routes, Route } from "react-router-dom";
import Home from "./pages/Home";
import Game from "./pages/Game";
import CoachChat from "./pages/CoachChat";
import Analysis from "./pages/Analysis";
import "./App.css";

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<Home />} />
        <Route path="/game/:id" element={<Game />} />
        <Route path="/coach" element={<CoachChat />} />
        <Route path="/game/:id/analysis" element={<Analysis />} />
      </Routes>
    </BrowserRouter>
  );
}

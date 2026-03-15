import { Link } from "react-router-dom";

interface Props {
  onMenuClick?: () => void;
  menuBadge?: number;
  onResign?: () => void;
}

export default function Nav({ onMenuClick, menuBadge, onResign }: Props = {}) {
  return (
    <nav className="nav">
      <Link to="/" className="nav-brand">
        <span className="nav-brand-icon">C</span>
        CastleRight
      </Link>
      <Link to="/">Games</Link>
      <Link to="/coach">Coach</Link>
      {onResign && (
        <button className="btn-resign" onClick={onResign}>Resign</button>
      )}
      {onMenuClick && (
        <button className="nav-hamburger mobile-only" onClick={onMenuClick}>
          <span className="hamburger-icon">☰</span>
          {menuBadge != null && menuBadge > 0 && (
            <span className="nav-badge">{menuBadge}</span>
          )}
        </button>
      )}
    </nav>
  );
}

interface Props {
  moves: string[]; // SAN moves
}

export default function MoveList({ moves }: Props) {
  const pairs: [number, string, string?][] = [];
  for (let i = 0; i < moves.length; i += 2) {
    pairs.push([Math.floor(i / 2) + 1, moves[i], moves[i + 1]]);
  }

  return (
    <div className="move-list">
      {pairs.map(([num, white, black]) => (
        <div key={num}>
          <span className="move-num">{num}.</span>
          <span>{white}</span>
          {black && <span> {black}</span>}
        </div>
      ))}
    </div>
  );
}

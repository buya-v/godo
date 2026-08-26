import React, { useState, useEffect } from 'react';
import useCommandPalette from '../hooks/useCommandPalette';

const CommandPalette: React.FC = () => {
  const { isOpen, query, setQuery, results, handleKeyDown } = useCommandPalette();

  if (!isOpen) {
    return null;
  }

  return (
    <div className="command-palette">
      <input
        type="text"
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        onKeyDown={handleKeyDown}
        placeholder="Search models and records..."
        autoFocus
      />
      <ul>
        {results.map((result, index) => (
          <li key={index}>{result}</li>
        ))}
      </ul>
    </div>
  );
};

export default CommandPalette;

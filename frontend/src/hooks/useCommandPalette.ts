import { useState, useEffect } from 'react';

const useCommandPalette = () => {
  const [isOpen, setIsOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<string[]>([]);

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'k' && (e.metaKey || e.ctrlKey)) {
        e.preventDefault();
        setIsOpen(!isOpen);
      }
    };

    window.addEventListener('keydown', handleKeyDown);

    return () => {
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, [isOpen]);

  useEffect(() => {
    // Simulate fetching results based on query
    const searchResults = ['Model A', 'Model B', 'Record 1', 'Record 2'].filter(result =>
      result.toLowerCase().includes(query.toLowerCase())
    );
    setResults(searchResults);
  }, [query]);

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Escape') {
      setIsOpen(false);
    }
  };

  return {
    isOpen,
    query,
    setQuery,
    results,
    handleKeyDown,
  };
};

export default useCommandPalette;

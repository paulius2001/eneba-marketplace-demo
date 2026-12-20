export function insights(prices: number[]) {
  if (!prices.length) return null
  const sorted = [...prices].sort((a,b)=>a-b)
  const n = sorted.length
  const lowest = sorted[0]
  const median = (sorted[Math.floor((n-1)/2)] + sorted[Math.floor(n/2)]) / 2
  return {
    lowest,
    average: sorted.reduce((sum,p)=>sum+p,0)/n,
    median,
    spread: sorted[n-1]-lowest,
    savings: median-lowest
  }
}

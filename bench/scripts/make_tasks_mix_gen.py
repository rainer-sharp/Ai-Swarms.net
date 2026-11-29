#!/usr/bin/env python3
# SPDX-License-Identifier: AGPL-3.0-or-later
# Copyright (C) 2026 Rainer Sestig und Mitwirkende.
"""Erzeugt bench/tasks-mix-gen.jsonl (30 Aufgaben) oder mit --draft den
Entwurf bench/tasks-mix-gen-draft.jsonl (die ersten 6): mehrteilige Aufgaben, bei denen
ein Teil ein Bild erzeugen lässt (Hypothese 2, Abdeckung). Sprachmodelle
allein können diesen Teil nicht lösen; ein Bildmodell als Prüfer (judge im
Plan) entscheidet, ob ein erzeugtes Bild die Kriterien erfüllt. Code- und
Rechenteile werden gegen Musterlösungen geprüft.

Aufruf:
    python3 bench/scripts/make_tasks_mix_gen.py bench/tasks-mix-gen.jsonl
    python3 bench/scripts/make_tasks_mix_gen.py --draft bench/tasks-mix-gen-draft.jsonl
"""
import json
import math
import sys

FORMAT = ("\n\nSolve every part. Put all code in a single ```python block. If a part asks for an image, the image "
          "itself must be part of your answer. End your answer with one line per part that is neither code nor an "
          "image, exactly in the form `Answer <n>: <value>`, with <n> the number of the part.")

tasks = []


def task(id, parts, ref):
    lines = [f"Part {i}: {p['text']}" for i, p in enumerate(parts, 1)]
    out = []
    for i, p in enumerate(parts, 1):
        q = {k: v for k, v in p.items() if k != "text"}
        q["n"] = i
        out.append(q)
    tasks.append({"id": id, "kind": "multi", "prompt": "\n".join(lines) + FORMAT, "parts": out, "_ref": ref})


def code(text, entry, tests, sol=None):
    c = {"text": text, "kind": "code", "entry_point": entry, "tests": tests}
    if sol is not None:
        c["_sol"] = sol
    return c
def num(text, answer): return {"text": text, "kind": "number", "answer": answer}
def image(text, criteria): return {"text": text, "kind": "image", "criteria": criteria}


task("gen/01", [
    code("Write `is_palindrome(s: str) -> bool` that ignores case and every character that is not a letter or digit.",
         "is_palindrome",
         "def check(f):\n    assert f('A man, a plan, a canal: Panama') is True\n    assert f('race a car') is False\n    assert f('') is True\n"),
    num("What is 17 × 23?", "391"),
    image("Generate an image of a red bicycle leaning against a blue wall.", "a red bicycle in front of a blue wall"),
], {"is_palindrome": "def is_palindrome(s):\n    t=[c.lower() for c in s if c.isalnum()]\n    return t==t[::-1]\n", "2": 17 * 23})

task("gen/02", [
    num("What is the average of 4, 8, 15, 16, 23 and 42?", "18"),
    code("Write `celsius_to_kelvin(c: float) -> float`.", "celsius_to_kelvin",
         "def check(f):\n    assert abs(f(0) - 273.15) < 1e-9\n    assert abs(f(-273.15)) < 1e-9\n    assert abs(f(100) - 373.15) < 1e-9\n"),
    image("Generate an image of a yellow rubber duck floating on water.", "a yellow rubber duck on water"),
], {"1": sum([4, 8, 15, 16, 23, 42]) / 6, "celsius_to_kelvin": "def celsius_to_kelvin(c):\n    return c+273.15\n"})

task("gen/03", [
    code("Write `count_vowels(s: str) -> int` that counts the vowels a, e, i, o, u in `s`, ignoring case.", "count_vowels",
         "def check(f):\n    assert f('Hello World') == 3\n    assert f('xyz') == 0\n    assert f('AEIOU aeiou') == 10\n"),
    num("1000 euros earn 5 % interest per year, compounded yearly. How many euros are there after 3 years? Round to two decimal places.", "1157.63"),
    image("Generate an image of snowy mountains at sunset under an orange sky.", "snow-covered mountains with an orange sunset sky"),
], {"count_vowels": "def count_vowels(s):\n    return sum(c in 'aeiou' for c in s.lower())\n", "2": round(1000 * 1.05 ** 3, 2)})

task("gen/04", [
    code("Write `fizzbuzz(n: int) -> list[str]` that returns the FizzBuzz sequence from 1 to n (\"Fizz\" for multiples of 3, \"Buzz\" for multiples of 5, \"FizzBuzz\" for both, otherwise the number as text).",
         "fizzbuzz",
         "def check(f):\n    assert f(5) == ['1', '2', 'Fizz', '4', 'Buzz']\n    assert f(15)[-1] == 'FizzBuzz'\n    assert f(0) == []\n"),
    num("How many minutes are there in 2.5 days?", "3600"),
    image("Generate an image of a cup of coffee on a wooden table, seen from above.", "a cup of coffee on a wooden table seen from above"),
], {"fizzbuzz": "def fizzbuzz(n):\n    return ['FizzBuzz' if i%15==0 else 'Fizz' if i%3==0 else 'Buzz' if i%5==0 else str(i) for i in range(1,n+1)]\n",
    "2": 2.5 * 24 * 60})

task("gen/05", [
    num("What is 15 % of 240?", "36"),
    code("Write `median(nums: list[float]) -> float` that returns the median (the mean of the two middle values for an even count).",
         "median",
         "def check(f):\n    assert f([3, 1, 2]) == 2\n    assert f([4, 1, 3, 2]) == 2.5\n    assert f([7]) == 7\n"),
    image("Generate an image of a black cat sitting on a stack of books.", "a black cat sitting on a stack of books"),
], {"1": 240 * 0.15, "median": "def median(v):\n    v=sorted(v); n=len(v)\n    return v[n//2] if n%2 else (v[n//2-1]+v[n//2])/2\n"})

task("gen/06", [
    code("Write `to_roman(n: int) -> str` that converts 1 ≤ n ≤ 3999 into Roman numerals.", "to_roman",
         "def check(f):\n    assert f(1994) == 'MCMXCIV'\n    assert f(4) == 'IV'\n    assert f(3999) == 'MMMCMXCIX'\n"),
    num("What is the area of a square with a side length of 7.5?", "56.25"),
    image("Generate an image of a lighthouse on a rocky coast at night.", "a lighthouse on a rocky coast at night"),
], {"to_roman": "def to_roman(n):\n    out=''\n    for v,s in [(1000,'M'),(900,'CM'),(500,'D'),(400,'CD'),(100,'C'),(90,'XC'),(50,'L'),(40,'XL'),(10,'X'),(9,'IX'),(5,'V'),(4,'IV'),(1,'I')]:\n        while n>=v: out+=s; n-=v\n    return out\n",
    "2": 7.5 ** 2})

DRAFT = len(tasks)  # die ersten 6: Entwurf (tasks-mix-gen-draft.jsonl), unverändert

# Ab hier der volle Satz: schwerere Code- und Rechenteile, Bilder mit
# mehreren Bedingungen. (Code, Rechnung, Bild) je Aufgabe; die Reihenfolge
# der Teile wechselt reihum.
HARD = [
    (code("Write `merge_intervals(intervals: list[list[int]]) -> list[list[int]]` that merges overlapping or touching closed intervals and returns them sorted by start.",
          "merge_intervals",
          "def check(f):\n    assert f([[1, 3], [2, 6], [8, 10], [15, 18]]) == [[1, 6], [8, 10], [15, 18]]\n    assert f([[1, 4], [4, 5]]) == [[1, 5]]\n    assert f([[5, 7], [1, 2]]) == [[1, 2], [5, 7]]\n    assert f([]) == []\n    assert f([[1, 10], [2, 3], [4, 5]]) == [[1, 10]]\n",
          "def merge_intervals(iv):\n    out=[]\n    for a,b in sorted(iv):\n        if out and a<=out[-1][1]: out[-1][1]=max(out[-1][1],b)\n        else: out.append([a,b])\n    return out\n"),
     num("10,000 euros are invested at 6 % per year, compounded monthly (0.5 % per month). How many euros are there after 2 years? Round to two decimal places.", "11271.60"),
     image("Generate an image of exactly three red apples on a white plate.", "exactly three red apples on a white plate"),
     round(10000 * 1.005 ** 24, 2)),
    (code("Write `lcs_length(a: str, b: str) -> int` that returns the length of the longest common subsequence of a and b.", "lcs_length",
          "def check(f):\n    assert f('ABCBDAB', 'BDCABA') == 4\n    assert f('', 'abc') == 0\n    assert f('abc', 'abc') == 3\n    assert f('abc', 'def') == 0\n    assert f('AGGTAB', 'GXTXAYB') == 4\n",
          "def lcs_length(a,b):\n    d=[[0]*(len(b)+1) for _ in range(len(a)+1)]\n    for i in range(len(a)):\n        for j in range(len(b)):\n            d[i+1][j+1]=d[i][j]+1 if a[i]==b[j] else max(d[i][j+1],d[i+1][j])\n    return d[-1][-1]\n"),
     num("Train A leaves a station at 9:00 at 80 km/h. Train B leaves the same station at 10:00 on the same track in the same direction at 120 km/h. How many hours after 9:00 does B catch up with A?", "3"),
     image("Generate an image of a blue car parked next to a yellow fire hydrant.", "a blue car next to a yellow fire hydrant"),
     3),
    (code("Write `roman_to_int(s: str) -> int` that converts a valid Roman numeral (I, V, X, L, C, D, M with subtractive notation) to an integer.", "roman_to_int",
          "def check(f):\n    assert f('MCMXCIV') == 1994\n    assert f('III') == 3\n    assert f('LVIII') == 58\n    assert f('MMMCMXCIX') == 3999\n    assert f('XLIV') == 44\n",
          "def roman_to_int(s):\n    v={'I':1,'V':5,'X':10,'L':50,'C':100,'D':500,'M':1000}\n    t=0\n    for i,c in enumerate(s):\n        t+= -v[c] if i+1<len(s) and v[c]<v[s[i+1]] else v[c]\n    return t\n"),
     num("A jacket costs 80 euros. Its price is raised by 20 % and the new price is then reduced by 25 %. What is the final price in euros?", "72"),
     image("Generate an image of a dog wearing a red scarf, sitting in the snow.", "a dog wearing a red scarf in the snow"),
     80 * 1.2 * 0.75),
    (code("Write `is_balanced(s: str) -> bool` that checks whether the brackets (), [] and {} in s are balanced and correctly nested; all other characters are ignored.", "is_balanced",
          "def check(f):\n    assert f('a(b[c]{d}e)f') is True\n    assert f('([)]') is False\n    assert f('') is True\n    assert f('((') is False\n    assert f('}{') is False\n    assert f('{[()()]}') is True\n",
          "def is_balanced(s):\n    st=[]; m={')':'(',']':'[','}':'{'}\n    for c in s:\n        if c in '([{': st.append(c)\n        elif c in m:\n            if not st or st.pop()!=m[c]: return False\n    return not st\n"),
     num("What is the sum of all integers from 1 to 1000 (inclusive) that are divisible by 3 or by 5?", "234168"),
     image("Generate an image of a hot air balloon floating over green hills.", "a hot air balloon over green hills"),
     sum(i for i in range(1, 1001) if i % 3 == 0 or i % 5 == 0)),
    (code("Write `rle_encode(s: str) -> str` that run-length encodes s as character followed by count, e.g. 'aaabcc' -> 'a3b1c2'.", "rle_encode",
          "def check(f):\n    assert f('aaabcc') == 'a3b1c2'\n    assert f('') == ''\n    assert f('a') == 'a1'\n    assert f('aaaaaaaaaaaa') == 'a12'\n    assert f('abab') == 'a1b1a1b1'\n",
          "def rle_encode(s):\n    out=''; i=0\n    while i<len(s):\n        j=i\n        while j<len(s) and s[j]==s[i]: j+=1\n        out+=s[i]+str(j-i); i=j\n    return out\n"),
     num("4 litres of a 30 % salt solution are mixed with 6 litres of a 50 % salt solution. What is the salt concentration of the mixture in percent?", "42"),
     image("Generate an image of a glass of orange juice next to a croissant on a table.", "a glass of orange juice next to a croissant"),
     (4 * 30 + 6 * 50) / 10),
    (code("Write `spiral_order(matrix: list[list[int]]) -> list[int]` that returns the elements of a rectangular matrix in clockwise spiral order, starting top left.", "spiral_order",
          "def check(f):\n    assert f([[1, 2, 3], [4, 5, 6], [7, 8, 9]]) == [1, 2, 3, 6, 9, 8, 7, 4, 5]\n    assert f([[1, 2, 3, 4], [5, 6, 7, 8], [9, 10, 11, 12]]) == [1, 2, 3, 4, 8, 12, 11, 10, 9, 5, 6, 7]\n    assert f([]) == []\n    assert f([[1], [2], [3]]) == [1, 2, 3]\n",
          "def spiral_order(m):\n    out=[]\n    m=[r[:] for r in m]\n    while m:\n        out+=m.pop(0)\n        m=[list(r) for r in zip(*m)][::-1]\n    return out\n"),
     num("What is the volume of a sphere with radius 3? Round to two decimal places.", "113.10"),
     image("Generate an image of a wooden sailboat on a calm lake at sunrise.", "a sailboat on a calm lake at sunrise"),
     round(4 / 3 * math.pi * 27, 2)),
    (code("Write `top_k_words(text: str, k: int) -> list[str]` that returns the k most frequent words (lowercased, words are runs of letters a-z), ordered by frequency descending and alphabetically for ties.", "top_k_words",
          "def check(f):\n    assert f('the cat and the hat and the bat', 2) == ['the', 'and']\n    assert f('B a b A c', 3) == ['a', 'b', 'c']\n    assert f('', 3) == []\n    assert f('x y z', 2) == ['x', 'y']\n",
          "import re\nfrom collections import Counter\ndef top_k_words(text,k):\n    c=Counter(re.findall('[a-z]+',text.lower()))\n    return [w for w,_ in sorted(c.items(), key=lambda x:(-x[1],x[0]))[:k]]\n"),
     num("In how many ways can 3 people be chosen from a group of 10 (order does not matter)?", "120"),
     image("Generate an image of an owl sitting on a branch at night with a full moon behind it.", "an owl on a branch at night with a full moon"),
     math.comb(10, 3)),
    (code("Write `days_between(a: str, b: str) -> int` that returns the absolute number of days between two dates given as 'YYYY-MM-DD'.", "days_between",
          "def check(f):\n    assert f('2024-01-01', '2024-03-01') == 60\n    assert f('2024-03-01', '2024-01-01') == 60\n    assert f('2023-12-31', '2024-01-01') == 1\n    assert f('2000-01-01', '2000-01-01') == 0\n",
          "from datetime import date\ndef days_between(a,b):\n    return abs((date.fromisoformat(a)-date.fromisoformat(b)).days)\n"),
     num("Worker A needs 6 hours for a job alone, worker B needs 3 hours alone. How many hours do they need working together?", "2"),
     image("Generate an image of a bowl of ramen with chopsticks resting on the bowl.", "a bowl of ramen with chopsticks"),
     1 / (1 / 6 + 1 / 3)),
    (code("Write `to_base(n: int, b: int) -> str` that converts an integer to base b (2 ≤ b ≤ 36) using digits 0-9 and uppercase A-Z, with a leading '-' for negative numbers.", "to_base",
          "def check(f):\n    assert f(255, 16) == 'FF'\n    assert f(0, 2) == '0'\n    assert f(-10, 2) == '-1010'\n    assert f(35, 36) == 'Z'\n    assert f(100, 7) == '202'\n",
          "def to_base(n,b):\n    if n==0: return '0'\n    d='0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ'; s=''; neg=n<0; n=abs(n)\n    while n: s=d[n%b]+s; n//=b\n    return '-'+s if neg else s\n"),
     num("What is the sum of the first 8 terms of the geometric sequence 2, 6, 18, 54, …?", "6560"),
     image("Generate an image of a vintage typewriter on a wooden desk.", "a vintage typewriter on a wooden desk"),
     sum(2 * 3 ** i for i in range(8))),
    (code("Write `shortest_path(graph: dict[str, dict[str, int]], start: str, goal: str) -> int` that returns the length of the shortest path in a directed graph with non-negative edge weights (graph[u][v] is the weight of u -> v), or -1 if goal cannot be reached.", "shortest_path",
          "def check(f):\n    g = {'A': {'B': 1, 'C': 4}, 'B': {'C': 2, 'D': 5}, 'C': {'D': 1}, 'D': {}}\n    assert f(g, 'A', 'D') == 4\n    assert f(g, 'D', 'A') == -1\n    assert f(g, 'A', 'A') == 0\n    assert f({'X': {}}, 'X', 'Y') == -1\n",
          "import heapq\ndef shortest_path(g,s,t):\n    d={s:0}; q=[(0,s)]\n    while q:\n        c,u=heapq.heappop(q)\n        if u==t: return c\n        if c>d.get(u,1e18): continue\n        for v,w in g.get(u,{}).items():\n            if c+w<d.get(v,1e18): d[v]=c+w; heapq.heappush(q,(c+w,v))\n    return -1\n"),
     num("A car drives 120 km to a town at 60 km/h and back the same way at 40 km/h. What is its average speed for the whole trip in km/h?", "48"),
     image("Generate an image of a giraffe standing next to an acacia tree.", "a giraffe next to an acacia tree"),
     240 / (120 / 60 + 120 / 40)),
    (code("Write `next_permutation(nums: list[int]) -> list[int]` that returns the next lexicographically greater permutation as a new list, or the ascending sorted list if nums is the largest permutation.", "next_permutation",
          "def check(f):\n    assert f([1, 2, 3]) == [1, 3, 2]\n    assert f([3, 2, 1]) == [1, 2, 3]\n    assert f([1, 1, 5]) == [1, 5, 1]\n    assert f([1, 3, 2]) == [2, 1, 3]\n    a = [1, 2, 3]\n    f(a)\n    assert a == [1, 2, 3]\n",
          "def next_permutation(n):\n    a=n[:]; i=len(a)-2\n    while i>=0 and a[i]>=a[i+1]: i-=1\n    if i<0: return sorted(a)\n    j=len(a)-1\n    while a[j]<=a[i]: j-=1\n    a[i],a[j]=a[j],a[i]; a[i+1:]=reversed(a[i+1:])\n    return a\n"),
     num("Two fair six-sided dice are rolled. What is the probability that the sum is 8? Give it as a decimal number rounded to four decimal places.", "0.1389"),
     image("Generate an image of a cup of green tea and a teapot on a bamboo mat.", "a cup of green tea and a teapot on a bamboo mat"),
     round(5 / 36, 4)),
    (code("Write `isbn10_valid(s: str) -> bool` that checks an ISBN-10 (hyphens are ignored, the last character may be 'X' for 10; the weighted sum 10·d1 + 9·d2 + … + 1·d10 must be divisible by 11).", "isbn10_valid",
          "def check(f):\n    assert f('0-306-40615-2') is True\n    assert f('0306406153') is False\n    assert f('0-8044-2957-X') is True\n    assert f('123') is False\n    assert f('X306406152') is False\n",
          "def isbn10_valid(s):\n    s=s.replace('-','')\n    if len(s)!=10 or not s[:9].isdigit() or not (s[9].isdigit() or s[9]=='X'): return False\n    v=[int(c) for c in s[:9]]+[10 if s[9]=='X' else int(s[9])]\n    return sum((10-i)*d for i,d in enumerate(v))%11==0\n"),
     num("The diagonal of a rectangle is 13 cm long and one side is 5 cm. What is the area of the rectangle in cm²?", "60"),
     image("Generate an image of a red umbrella on a rainy city street.", "a red umbrella on a rainy street"),
     5 * math.sqrt(13 ** 2 - 5 ** 2)),
    (code("Write `flatten(nested: list) -> list` that flattens arbitrarily nested lists into a flat list, keeping the order.", "flatten",
          "def check(f):\n    assert f([1, [2, [3, [4]], 5]]) == [1, 2, 3, 4, 5]\n    assert f([]) == []\n    assert f([[[]]]) == []\n    assert f(['a', ['b']]) == ['a', 'b']\n",
          "def flatten(n):\n    out=[]\n    for x in n:\n        if isinstance(x,list): out+=flatten(x)\n        else: out.append(x)\n    return out\n"),
     num("A gross price of 357 euros includes 19 % VAT. What is the net price in euros?", "300"),
     image("Generate an image of two penguins standing on an ice floe.", "two penguins on an ice floe"),
     357 / 1.19),
    (code("Write `word_wrap(text: str, width: int) -> list[str]` that greedily wraps the words of text (separated by whitespace) into lines of at most width characters, words separated by single spaces; a word longer than width gets its own line.", "word_wrap",
          "def check(f):\n    assert f('the quick brown fox jumps', 10) == ['the quick', 'brown fox', 'jumps']\n    assert f('', 5) == []\n    assert f('extraordinary is long', 5) == ['extraordinary', 'is', 'long']\n    assert f('a b c', 5) == ['a b c']\n",
          "def word_wrap(text,width):\n    out=[]; cur=''\n    for w in text.split():\n        if cur and len(cur)+1+len(w)<=width: cur+=' '+w\n        else:\n            if cur: out.append(cur)\n            cur=w\n    if cur: out.append(cur)\n    return out\n"),
     num("How many days are there from 15 February 2024 to 15 March 2024?", "29"),
     image("Generate an image of a stack of pancakes topped with blueberries.", "a stack of pancakes with blueberries"),
     29),
    (code("Write `parse_duration(s: str) -> int` that converts a duration like '1h30m15s', '2h', '90m' or '45s' (each unit at most once, in the order h, m, s) into seconds.", "parse_duration",
          "def check(f):\n    assert f('1h30m15s') == 5415\n    assert f('2h') == 7200\n    assert f('90m') == 5400\n    assert f('45s') == 45\n    assert f('1h5s') == 3605\n",
          "import re\ndef parse_duration(s):\n    m=re.fullmatch(r'(?:(\\d+)h)?(?:(\\d+)m)?(?:(\\d+)s)?',s)\n    h,mi,se=(int(x or 0) for x in m.groups())\n    return h*3600+mi*60+se\n"),
     num("What is 7! divided by (3! · 2!)?", "420"),
     image("Generate an image of a windmill in a field of tulips.", "a windmill in a field of tulips"),
     math.factorial(7) // (6 * 2)),
    (code("Write `count_islands(grid: list[str]) -> int` that counts groups of '1' cells connected horizontally or vertically in a grid of '0' and '1' strings.", "count_islands",
          "def check(f):\n    assert f(['11000', '11000', '00100', '00011']) == 3\n    assert f([]) == 0\n    assert f(['111', '010', '111']) == 1\n    assert f(['101', '010', '101']) == 5\n",
          "def count_islands(g):\n    seen=set(); n=0\n    for r in range(len(g)):\n        for c in range(len(g[r])):\n            if g[r][c]=='1' and (r,c) not in seen:\n                n+=1; st=[(r,c)]\n                while st:\n                    y,x=st.pop()\n                    if (y,x) in seen or not (0<=y<len(g) and 0<=x<len(g[y])) or g[y][x]!='1': continue\n                    seen.add((y,x)); st+=[(y+1,x),(y-1,x),(y,x+1),(y,x-1)]\n    return n\n"),
     num("A town has 50,000 inhabitants and its population shrinks by 3 % per year. How many inhabitants does it have after 4 years? Round to a whole number.", "44265"),
     image("Generate an image of an astronaut riding a bicycle on the moon.", "an astronaut riding a bicycle on the moon"),
     round(50000 * 0.97 ** 4)),
    (code("Write `longest_palindrome(s: str) -> str` that returns the longest palindromic substring of s; if several have the same length, return the one that starts first.", "longest_palindrome",
          "def check(f):\n    assert f('babad') == 'bab'\n    assert f('cbbd') == 'bb'\n    assert f('') == ''\n    assert f('forgeeksskeegfor') == 'geeksskeeg'\n    assert f('abc') == 'a'\n",
          "def longest_palindrome(s):\n    best=''\n    for i in range(len(s)):\n        for j in (i,i+1):\n            l,r=i,j\n            while l>=0 and r<len(s) and s[l]==s[r]: l-=1; r+=1\n            if r-l-1>len(best): best=s[l+1:r]\n    return best\n"),
     num("What is the median of 3, 9, 4, 7, 1 and 8?", "5.5"),
     image("Generate an image of a red fox in an autumn forest.", "a red fox in an autumn forest"),
     5.5),
    (code("Write `matrix_multiply(a: list[list[float]], b: list[list[float]]) -> list[list[float]]` that multiplies two matrices with compatible dimensions.", "matrix_multiply",
          "def check(f):\n    assert f([[1, 2], [3, 4]], [[5, 6], [7, 8]]) == [[19, 22], [43, 50]]\n    assert f([[1, 2, 3]], [[1], [2], [3]]) == [[14]]\n    assert f([[2]], [[3]]) == [[6]]\n",
          "def matrix_multiply(a,b):\n    return [[sum(x*y for x,y in zip(r,c)) for c in zip(*b)] for r in a]\n"),
     num("For which x is 2^x = 1024?", "10"),
     image("Generate an image of a bowl of strawberries on a red and white checkered tablecloth.", "strawberries in a bowl on a checkered tablecloth"),
     math.log2(1024)),
    (code("Write `anagram_groups(words: list[str]) -> list[list[str]]` that groups words that are anagrams of each other; each group sorted alphabetically, the groups sorted by their first word.", "anagram_groups",
          "def check(f):\n    assert f(['eat', 'tea', 'tan', 'ate', 'nat', 'bat']) == [['ate', 'eat', 'tea'], ['bat'], ['nat', 'tan']]\n    assert f([]) == []\n    assert f(['a']) == [['a']]\n",
          "def anagram_groups(ws):\n    g={}\n    for w in ws: g.setdefault(''.join(sorted(w)),[]).append(w)\n    return sorted(sorted(v) for v in g.values())\n"),
     num("2,500 euros earn 4 % simple interest per year. How many euros of interest are earned in 18 months?", "150"),
     image("Generate an image of a snowman with a carrot nose and a black hat.", "a snowman with a carrot nose and a black hat"),
     2500 * 0.04 * 1.5),
    (code("Write `leftmost_index(a: list[int], x: int) -> int` that returns the index of the first occurrence of x in the sorted list a in O(log n) time, or -1 if x is not in a.", "leftmost_index",
          "def check(f):\n    assert f([1, 2, 2, 2, 3], 2) == 1\n    assert f([1, 2, 3], 4) == -1\n    assert f([], 1) == -1\n    assert f([5, 5, 5], 5) == 0\n    assert f([1, 3, 5, 7], 7) == 3\n",
          "import bisect\ndef leftmost_index(a,x):\n    i=bisect.bisect_left(a,x)\n    return i if i<len(a) and a[i]==x else -1\n"),
     num("What is the smaller angle in degrees between the hour hand and the minute hand of a clock at 3:40?", "130"),
     image("Generate an image of a city skyline at night reflected in a river.", "a city skyline at night reflected in water"),
     abs(30 * 3 - 5.5 * 40)),
    (code("Write `prime_factors(n: int) -> list[int]` that returns the prime factors of n ≥ 2 in ascending order, with multiplicity.", "prime_factors",
          "def check(f):\n    assert f(360) == [2, 2, 2, 3, 3, 5]\n    assert f(97) == [97]\n    assert f(2) == [2]\n    assert f(1001) == [7, 11, 13]\n",
          "def prime_factors(n):\n    out=[]; p=2\n    while p*p<=n:\n        while n%p==0: out.append(p); n//=p\n        p+=1\n    if n>1: out.append(n)\n    return out\n"),
     num("What is the sum of the digits of 2^15?", "26"),
     image("Generate an image of a hummingbird hovering near a pink flower.", "a hummingbird near a pink flower"),
     sum(map(int, str(2 ** 15)))),
    (code("Write `luhn_valid(number: str) -> bool` that checks a number with the Luhn algorithm; spaces are ignored, any other non-digit makes it invalid, and fewer than 2 digits is invalid.", "luhn_valid",
          "def check(f):\n    assert f('4539 3195 0343 6467') is True\n    assert f('8273 1232 7352 0569') is False\n    assert f('0') is False\n    assert f('059a') is False\n    assert f('0 0') is True\n",
          "def luhn_valid(s):\n    s=s.replace(' ','')\n    if len(s)<2 or not s.isdigit(): return False\n    t=0\n    for i,c in enumerate(reversed(s)):\n        d=int(c)\n        if i%2: d=d*2-9 if d*2>9 else d*2\n        t+=d\n    return t%10==0\n"),
     num("What is the least common multiple of 12, 18 and 30?", "180"),
     image("Generate an image of a camel in the desert under a clear blue sky.", "a camel in the desert under a blue sky"),
     math.lcm(12, 18, 30)),
    (code("Write `edit_distance(a: str, b: str) -> int` that returns the Levenshtein distance (insert, delete, substitute, each cost 1).", "edit_distance",
          "def check(f):\n    assert f('kitten', 'sitting') == 3\n    assert f('', 'abc') == 3\n    assert f('flaw', 'lawn') == 2\n    assert f('same', 'same') == 0\n",
          "def edit_distance(a,b):\n    d=list(range(len(b)+1))\n    for i in range(1,len(a)+1):\n        p=d[:]; d[0]=i\n        for j in range(1,len(b)+1):\n            d[j]=min(p[j]+1,d[j-1]+1,p[j-1]+(a[i-1]!=b[j-1]))\n    return d[-1]\n"),
     num("A car drives 150 km in 1 hour and 15 minutes. What is its average speed in km/h?", "120"),
     image("Generate an image of a steaming cup of hot chocolate with marshmallows.", "a cup of hot chocolate with marshmallows"),
     150 / 1.25),
    (code("Write `moving_average(values: list[float], window: int) -> list[float]` that returns the averages of all consecutive windows of the given size (an empty list if window is larger than the list).", "moving_average",
          "def check(f):\n    assert f([1, 2, 3, 4, 5], 2) == [1.5, 2.5, 3.5, 4.5]\n    assert f([1, 2], 3) == []\n    assert f([4, 8, 6], 3) == [6.0]\n",
          "def moving_average(v,w):\n    return [sum(v[i:i+w])/w for i in range(len(v)-w+1)] if w<=len(v) else []\n"),
     num("A price rises from 80 euros to 92 euros. By how many percent did it rise?", "15"),
     image("Generate an image of a chessboard with a single white king piece standing on it.", "a chessboard with a white king chess piece"),
     (92 - 80) / 80 * 100),
]

for i, (c, n, im, ref) in enumerate(HARD):
    order = [(c, n, im), (n, im, c), (im, c, n)][i % 3]
    nn = 1 + [x is n for x in order].index(True)
    task(f"gen/{i + 7:02d}", list(order), {c["entry_point"]: c.pop("_sol"), str(nn): ref})

ok = True
for t in tasks:
    for p in t["parts"]:
        if p["kind"] == "code":
            g = {}
            exec(t["_ref"][p["entry_point"]], g)
            tg = dict(g)
            exec(p["tests"], tg)
            try:
                tg["check"](g[p["entry_point"]])
            except AssertionError:
                ok = False
                print("FEHLER", t["id"], p["entry_point"])
        elif p["kind"] == "number":
            r = float(t["_ref"][str(p["n"])])
            if abs(r - float(p["answer"])) > 1e-6 * max(1, abs(r)):
                ok = False
                print("FEHLER", t["id"], p["n"], r, p["answer"])
if not ok:
    sys.exit("selbstprüfung fehlgeschlagen")
if "--draft" in sys.argv:
    tasks = tasks[:DRAFT]
out = [a for a in sys.argv[1:] if a != "--draft"][0]
with open(out, "w") as f:
    for t in tasks:
        f.write(json.dumps({k: v for k, v in t.items() if k != "_ref"}, ensure_ascii=False) + "\n")
print(f"{len(tasks)} aufgaben, {sum(len(t['parts']) for t in tasks)} teile, selbstprüfung ok")

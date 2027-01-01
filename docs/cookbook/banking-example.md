# Cookbook: CLI Banking Simulator

A menu-driven bank: check balance, deposit, withdraw (with
insufficient-balance validation), transaction history. Two versions:
in-memory (`examples/bank/`) and saving to JSON
(`examples/bank-persistent/`).

> Honest scope: this is a simulator. Tricks has no database, auth,
> or crypto yet, so a production bank is not currently possible.

## Folder structure

```text
examples/bank/
  tricks.info
  main.trx
examples/bank-persistent/
  tricks.info
  main.trx
  account.json   (created on first exit)
```

## Complete source (in-memory)

```tricks
-- TRICKS BANK: a simple CLI banking app.
balance = 5000
history = ["Account opened: Rs. 5,000"]
running = yes

while running
    say ""
    say "TRICKS BANK"
    say "Balance: Rs. [balance]"
    say ""
    say "1. Check balance"
    say "2. Deposit money"
    say "3. Withdraw money"
    say "4. Transaction history"
    say "5. Exit"
    choice = ask "Choose an option: "

    if choice = "1"
        say "Your balance is Rs. [balance]"
    else if choice = "2"
        amount = number from ask "Deposit amount: Rs. " or else 0
        if amount > 0
            add amount to balance
            add "Deposited Rs. [amount]" to history
            say "Deposited. New balance: Rs. [balance]"
        else
            say "Please enter a valid amount."
    else if choice = "3"
        amount = number from ask "Withdraw amount: Rs. " or else 0
        if amount <= 0
            say "Please enter a valid amount."
        else if amount > balance
            say "Not enough balance."
        else
            balance = balance - amount
            add "Withdrew Rs. [amount]" to history
            say "Withdrawn. New balance: Rs. [balance]"
    else if choice = "4"
        say "Transaction history:"
        for entry in history
            say "- [entry]"
    else if choice = "5"
        say "Thank you for using TRICKS BANK."
        running = no
    else
        say "Invalid option, try again."
```

## Complete source (saving version)

```tricks
-- TRICKS BANK with saving: balance and history live in
-- account.json, so they survive between runs.
use files
use json

a Account has
    Balance number
    History list of text

starting_history = ["Account opened: Rs. 5,000"]
account = Account Balance 5000, History starting_history
if file "account.json" exists
    saved = read file "account.json" or else ""
    account = read json saved as Account or else account

running = yes
while running
    say ""
    say "TRICKS BANK"
    say "Balance: Rs. [account.Balance]"
    say "1. Check balance"
    say "2. Deposit money"
    say "3. Withdraw money"
    say "4. Transaction history"
    say "5. Exit"
    choice = ask "Choose an option: "
    if choice = "1"
        say "Your balance is Rs. [account.Balance]"
    else if choice = "2"
        amount = number from ask "Deposit amount: Rs. " or else 0
        if amount > 0
            account.Balance = account.Balance + amount
            history = account.History
            add "Deposited Rs. [amount]" to history
            account.History = history
            say "Deposited. New balance: Rs. [account.Balance]"
        else
            say "Please enter a valid amount."
    else if choice = "3"
        amount = number from ask "Withdraw amount: Rs. " or else 0
        if amount <= 0
            say "Please enter a valid amount."
        else if amount > account.Balance
            say "Not enough balance."
        else
            account.Balance = account.Balance - amount
            history = account.History
            add "Withdrew Rs. [amount]" to history
            account.History = history
            say "Withdrawn. New balance: Rs. [account.Balance]"
    else if choice = "4"
        for entry in account.History
            say "- [entry]"
    else if choice = "5"
        running = no
    else
        say "Invalid option, try again."

try
    data = turn account into json
    write data to file "account.json"
    say "Saved. Thank you for using TRICKS BANK."
catch problem
    say "Could not save: [problem]"
```

## Constructs used

- Menu pattern: `while running` + `say` menu + `ask` + `if`/`else if`
  chain on the text choice. This is the current Tricks CLI pattern;
  there is no command/flag framework yet.
- `amount = number from ask "..." or else 0` — input conversion with
  a safe fallback; validation with `if amount > balance`.
- `add amount to balance`, `add "..." to history` — exact `add`
  shape, plain-name target. Note the saving version cannot write
  `add amount to account.Balance` (target must be a plain name), so
  it uses `account.Balance = account.Balance + amount` and a
  temporary list for history.
- Persistence: `use files` + `use json`, a group `Account`,
  `read json saved as Account or else account` to load,
  `turn account into json` + `write data to file "account.json"` to
  save. JSON keys are lower-case (`balance`, `history`).

## Run it

```text
tricks run examples/bank
tricks run examples/bank-persistent
```

## Verified output (saving version, deposit then restart)

Input run 1: `2`, `1500`, `5`. Input run 2: `1`, `4`, `5`.

```text
TRICKS BANK
Balance: Rs. 5000
1. Check balance
2. Deposit money
3. Withdraw money
4. Transaction history
5. Exit
Choose an option: Deposit amount: Rs. Deposited. New balance: Rs. 6500
...
Saved. Thank you for using TRICKS BANK.
--- second run ---
TRICKS BANK
Balance: Rs. 6500
...
Choose an option: Your balance is Rs. 6500
...
- Account opened: Rs. 5,000
- Deposited Rs. 1500
```

The balance survived the restart: `account.json` contains
`{"balance": 6500, "history": [...]}` (pretty-printed).

## Tests

```text
tricks check examples/bank
tricks check examples/bank-persistent
printf '1\n2\n1500\n3\n2000\n3\n99999\n4\n5\n' | tricks run examples/bank/main.trx
```

Expected: balance 5000 -> 6500 -> 4500, the 99999 withdrawal is
refused with "Not enough balance.", history lists all three
entries, clean exit.

## Common mistakes

- Comparing the menu choice as a number: `ask` returns text, so
  compare `choice = "1"`, not `choice = 1`.
- `add amount to account.Balance` — `add` needs a plain name.
- Forgetting `or else` on `number from ask ...` — unhandled failure
  is a compile error.
- Expecting the in-memory version to remember anything: use the
  saving version for persistence.

import Std:Maybe (Maybe)
import Std:Result (Result)

-- | Write a value as text, without ending the line. The text is that of show. The console of a
-- browser only shows whole lines. There the text waits until its line ends, or until the
-- program has nothing to do.
--
--     print 1    -- writes 1
--
export
print : Show a => a -> ()
print x =
    write (show x)


-- | The same, and end the line.
--
--     println [1, 2]    -- writes [1, 2] and a line break
--
export
println : Show a => a -> ()
println x =
    writeLine (show x)


external write : String -> ()

external writeLine : String -> ()


-- A browser does not have any of the functions below. A program for one that can reach them does not compile.


-- | Print a text, and read a line of the input. The line break at its end is left out. At the end of the
-- input there is no line, and the result is Nothing.
--
--     readLine "Your name? "    -- Just "Ann Smith"
--
export external readLine : String -> Maybe String

export external readFile : String -> Result String String

export external writeFile : String -> String -> Result () String

export external appendFile : String -> String -> Result () String

export external fileExists : String -> Bool

export external listDir : String -> Result [String] String

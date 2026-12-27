# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.333'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.333/aviary_v1.0.333_darwin_arm64.tar.gz'
      sha256 '5dfaaa2ae64e6df0fb490554392a26982604d5a0282d70f1d1837a9933935b7c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.333/aviary_v1.0.333_darwin_amd64.tar.gz'
      sha256 '9ed1a4c74f207cb2a20fc4eeb65ab56c4f8f8895455bd4b3218e6b75502be10b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.333/aviary_v1.0.333_linux_arm64.tar.gz'
      sha256 '4f57d774097be63ce5e25b660dfa5589cd62b41c3acf5778ac036a8224be12ba'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.333/aviary_v1.0.333_linux_amd64.tar.gz'
      sha256 '12f2bbc9f055d65ee90fee0fd14cfa59a399faf7e54bb98ef257eb7ad29d492e'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

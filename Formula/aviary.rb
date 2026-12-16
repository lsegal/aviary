# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.196'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.196/aviary_v1.0.196_darwin_arm64.tar.gz'
      sha256 '5ad7e233d03249a7d0a326d6b2222c1c118ad91cb19bb767d65ed1855a2b847c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.196/aviary_v1.0.196_darwin_amd64.tar.gz'
      sha256 'a6340e48f17aa0ed957e7918b6a35235d5a81861d76b341f0513f25ccec9f2de'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.196/aviary_v1.0.196_linux_arm64.tar.gz'
      sha256 '332d63f701832516fb3bb9c9ac888e6ce763d6a78e1031ec01b9b76ed4bec9f4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.196/aviary_v1.0.196_linux_amd64.tar.gz'
      sha256 'b4040e0b015a53961a48dc7866129c5743147e1b0ff5ed9459fbbd2ffd69d93f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

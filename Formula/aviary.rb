# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.165'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.165/aviary_v1.0.165_darwin_arm64.tar.gz'
      sha256 '91182fa85b7bcbb57a51124965f713ef1a086a21fb5c6329a196293f7196a4d4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.165/aviary_v1.0.165_darwin_amd64.tar.gz'
      sha256 '8e894555b946ce47004b80e22c352ec6bee06b2efebb3b56eeca16a7b58eafed'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.165/aviary_v1.0.165_linux_arm64.tar.gz'
      sha256 '642c7e9695fc82f4626554cfad2943beb564b4661c56675b4bb73a59c95e9c47'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.165/aviary_v1.0.165_linux_amd64.tar.gz'
      sha256 'a52ee099d3bfdca4c890835edabe07bc357e1e79f47b2c1e78808ae0b00bba18'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.116'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.116/aviary_v1.0.116_darwin_arm64.tar.gz'
      sha256 '8df6d155dfe2bd97ca297e9414bfed01080c14c31fdb796bc9afeb59ce1d2022'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.116/aviary_v1.0.116_darwin_amd64.tar.gz'
      sha256 '6984bce59471ffe27d872023b74721bc8493839e78b63db513f3ec5a2a65e6a7'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.116/aviary_v1.0.116_linux_arm64.tar.gz'
      sha256 'a4c2663875d1ab208fad0c7a70a39a1896268f106870932def8413cfd5348153'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.116/aviary_v1.0.116_linux_amd64.tar.gz'
      sha256 'cedc9d94cc3bb44ccbf7d993ab91bbc98749e2c868278bb9e404fa4eed4093c4'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

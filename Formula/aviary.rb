# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.334'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.334/aviary_v1.0.334_darwin_arm64.tar.gz'
      sha256 '45328fa1402f10b76e2c836f79d8b2f348e3d50ce70414579ef9cc2aed6007fe'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.334/aviary_v1.0.334_darwin_amd64.tar.gz'
      sha256 'e1d29ca96f949405de801c8b9b59a20595948dafbde5c9999105991be1f0d0cd'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.334/aviary_v1.0.334_linux_arm64.tar.gz'
      sha256 '0fab68ffe49f27c265655e142925b2a7d3f6b7f93e074e03eb9a8dca95b444c5'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.334/aviary_v1.0.334_linux_amd64.tar.gz'
      sha256 '610dcb352e67a8940ce34372657b49e3c91ff1290912f90bb3de439a74cde1d7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

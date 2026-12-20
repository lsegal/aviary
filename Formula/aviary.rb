# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.253'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.253/aviary_v1.0.253_darwin_arm64.tar.gz'
      sha256 '35839ba02f40ebefbed2cd40b43e549315ad3696335600e13d41c742e4c25dab'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.253/aviary_v1.0.253_darwin_amd64.tar.gz'
      sha256 '9f32763d4730f0bb72841cf056280d72ff259f93343aabf817abcec0bc00d72e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.253/aviary_v1.0.253_linux_arm64.tar.gz'
      sha256 '956d71ecbb013705f85f880be24f96cc2a98988971f844ea941b742b7e0b609b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.253/aviary_v1.0.253_linux_amd64.tar.gz'
      sha256 'd913bdd074e964f456b6eadf676fb3ad68bdc295cf07fc02b9dcb4340e013afe'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.254'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.254/aviary_v1.0.254_darwin_arm64.tar.gz'
      sha256 '909eac3e70cd81934c56ab4b2bc7e929b7d42becb3a87f9d2bb6bbf4b3dd87d2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.254/aviary_v1.0.254_darwin_amd64.tar.gz'
      sha256 '4342c0932a5baa503dff5b5562d7353929e52ab747bedcd5b8c3b41e47c763d0'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.254/aviary_v1.0.254_linux_arm64.tar.gz'
      sha256 '10e5b638ab8120555271f36a6e7c60620895fa301a0afa915d4e52655e0c03c4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.254/aviary_v1.0.254_linux_amd64.tar.gz'
      sha256 '73e3a7b70eadf7489ef70fb0ec7d4c4a2930b370c8c42e42a5730a39a823fc07'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

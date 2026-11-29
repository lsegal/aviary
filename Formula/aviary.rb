# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.40'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.40/aviary_v1.0.40_darwin_arm64.tar.gz'
      sha256 'b123d80658340831f71169e781d505f9d27f79959726f676c516ab8f9600ba33'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.40/aviary_v1.0.40_darwin_amd64.tar.gz'
      sha256 '52bccb6888f4c06a37e499aaf64852cbde7b65e5e91b8ae3bd2afc4af03ee59c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.40/aviary_v1.0.40_linux_arm64.tar.gz'
      sha256 'c5c84e917996d2867aa381231ab6be2efd92f81b8ba37b433bfd7eff76aadf9c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.40/aviary_v1.0.40_linux_amd64.tar.gz'
      sha256 '9c24204b1e0ee34d1d0f139a3df45e26bbbe5d79c80bff9765de1ce0ee160cff'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.351'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.351/aviary_v1.0.351_darwin_arm64.tar.gz'
      sha256 'd8b92bd770844fa4a17bb788d2748d7343a0312451c1763b8cee777287c3c84b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.351/aviary_v1.0.351_darwin_amd64.tar.gz'
      sha256 '687fdb7761ee6f6529b3f84d645d098e4153a882f997c39f074ec4a0230dd5b7'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.351/aviary_v1.0.351_linux_arm64.tar.gz'
      sha256 '2b08ffd070ca1bd4622dbc4a85b6a1c8db665a80efda10ea72e8fa81efc3bb4a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.351/aviary_v1.0.351_linux_amd64.tar.gz'
      sha256 '84a30e555d25b0e047cae1f620625487a4f03755f52228b92d593b72992a3737'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

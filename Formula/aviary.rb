# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.223'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.223/aviary_v1.0.223_darwin_arm64.tar.gz'
      sha256 '2725bad2ea1d9c43a0bce907ae35026edc5eaf2a90f64b711f262c4a4db81021'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.223/aviary_v1.0.223_darwin_amd64.tar.gz'
      sha256 'c16c4143e426be8f2d183ea70b947d4db5053fee3c47942f6d4d19010837c1ce'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.223/aviary_v1.0.223_linux_arm64.tar.gz'
      sha256 '4898d3e20db8f068843d0ebae13aa4830363cd06afb8ba3ec6e018c8d5d1be1f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.223/aviary_v1.0.223_linux_amd64.tar.gz'
      sha256 '92cd742961739cc17ecfa16dad92eb489096fe115d88cb30373a418c16cce0be'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
